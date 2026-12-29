#!/usr/bin/env node
/**
 * CDP-driven performance harness for the running LobeHub Desktop app.
 *
 * Usage:
 *   node apps/desktop/scripts/perf/desktopPerf.mjs [--port N] [--target SUBSTR]
 *     [--scenario idle|scroll|streaming|click|working|hidden|all] [--seconds N]
 *     [--check] [--budget FILE]
 *
 * The harness attaches to the already-running Electron app over its remote
 * debugging port. It measures renderer main-thread metrics from
 * `Performance.getMetrics`, long tasks from a long-animation-frame observer,
 * frame gaps from a separate rAF sampling pass, and process CPU from
 * `SystemInfo.getProcessInfo`. Pure functions are exported for unit tests;
 * importing this module opens no socket.
 */
import { readFileSync, realpathSync } from 'node:fs';
import path from 'node:path';
import { performance } from 'node:perf_hooks';
import process from 'node:process';
import { fileURLToPath, pathToFileURL } from 'node:url';

const SCRIPT_DIR = path.dirname(fileURLToPath(import.meta.url));

export const DEFAULT_BUDGET_PATH = path.join(SCRIPT_DIR, 'budget.json');
export const NA = 'n/a';
export const BUDGET_METRICS = [
  'taskMsPerSec',
  'layoutsPerSec',
  'recalcsPerSec',
  'longestTaskMs',
  'p95FrameGapMs',
];
export const INTERACTIVE_SCENARIOS = ['idle', 'scroll', 'streaming', 'click', 'working'];
export const SCENARIOS = [...INTERACTIVE_SCENARIOS, 'hidden'];

const DEFAULT_PORT = 9222;
const DEFAULT_SECONDS = 5;
const DEFAULT_SCENARIO = 'all';
const TARGET_URL_PREFIX = 'app://renderer';

const PREFLIGHT_DURATION_MS = 300;
const PREFLIGHT_MIN_FRAMES = 2;
const FRAME_SAMPLE_MAX_SECONDS = 2;

const SCROLL_INTERVAL_MS = 100;
const SCROLL_DIRECTION_PERIOD_MS = 1000;
const SCROLL_DELTA_Y = 150;

const STREAM_INTERVAL_MS = 40; // 25 chunks per second
const CLICK_ACTION_PAUSE_MS = 140;
const CLICK_STEP_GAP_MS = 60;
const STATUS_TRAY_TIMEOUT_MS = 5000;

const HTTP_TIMEOUT_MS = 5000;
const CDP_CALL_TIMEOUT_MS = 15_000;
const CDP_CONNECT_TIMEOUT_MS = 5000;

const PROBE_KEY = '__lobeDesktopPerfProbe__';
const COLLECTOR_KEY = '__lobeDesktopPerfCollector__';
const LOAF_KEY = '__lobeDesktopPerfLoaf__';
const STREAM_KEY = '__lobeDesktopPerfStreaming__';
const CLICK_HELPER_KEY = '__lobeDesktopPerfClick__';
const WORKING_KEY = '__lobeDesktopPerfWorking__';

const USAGE = `Usage: node apps/desktop/scripts/perf/desktopPerf.mjs [options]

Options:
  --port N          remote debugging port (default: $LOBE_PERF_PORT, then ${DEFAULT_PORT})
  --target SUBSTR   attach to the page target whose URL or title contains SUBSTR
  --scenario NAME   ${INTERACTIVE_SCENARIOS.join(' | ')} | hidden | all
                    (comma-separated lists allowed; "all" = every interactive scenario)
  --seconds N       measurement window per scenario in seconds (default: ${DEFAULT_SECONDS})
  --check           compare every measured scenario with the budget file
  --budget FILE     budget file for --check (default: scripts/perf/budget.json)
  --help            show this help`;

// ---------------------------------------------------------------------------
// Pure functions — no connection, no I/O beyond reading the caller's arguments
// ---------------------------------------------------------------------------

export class CliUsageError extends Error {}

export const roundToTenth = (value) => {
  const rounded = Math.round((Number(value) + Number.EPSILON) * 10) / 10;
  return Object.is(rounded, -0) ? 0 : rounded;
};

export const formatNumber = (value) => {
  if (value === null || value === undefined || value === NA) return NA;
  const number = typeof value === 'number' ? value : Number(value);
  if (!Number.isFinite(number)) return NA;
  const rounded = roundToTenth(number);
  return Number.isInteger(rounded) ? String(rounded) : rounded.toFixed(1);
};

export const metricsToMap = (metrics) => {
  const map = {};
  const list = Array.isArray(metrics)
    ? metrics
    : Array.isArray(metrics?.metrics)
      ? metrics.metrics
      : [];
  for (const entry of list) {
    if (!entry || typeof entry.name !== 'string') continue;
    const numeric = Number(entry.value);
    if (Number.isFinite(numeric)) map[entry.name] = numeric;
  }
  return map;
};

export const computeMainThreadMetrics = (metricsBefore, metricsAfter, elapsedSeconds) => {
  const elapsed = Number(elapsedSeconds);
  if (!(elapsed > 0)) throw new RangeError('elapsedSeconds must be positive');
  const before = metricsToMap(metricsBefore);
  const after = metricsToMap(metricsAfter);
  const delta = (name) => (after[name] ?? 0) - (before[name] ?? 0);
  return {
    taskMsPerSec: (delta('TaskDuration') * 1000) / elapsed,
    layoutsPerSec: delta('LayoutCount') / elapsed,
    recalcsPerSec: delta('RecalcStyleCount') / elapsed,
  };
};

/**
 * Nearest-rank percentile: rank = ceil(percentile / 100 * N), 1-based. Empty
 * input returns 0 so a window with no samples stays numeric.
 */
export const percentileNearestRank = (values, percentile) => {
  const sorted = (Array.isArray(values) ? values : [])
    .map((value) => Number(value))
    .filter((value) => Number.isFinite(value))
    .sort((a, b) => a - b);
  if (sorted.length === 0) return 0;
  const p = Math.min(100, Math.max(0, Number(percentile)));
  if (p === 0) return sorted[0];
  const rank = Math.ceil((p / 100) * sorted.length);
  const index = Math.min(sorted.length - 1, Math.max(0, rank - 1));
  return sorted[index];
};

export const frameGaps = (timestamps) => {
  const list = (Array.isArray(timestamps) ? timestamps : [])
    .map((value) => Number(value))
    .filter((value) => Number.isFinite(value));
  const gaps = [];
  for (let index = 1; index < list.length; index += 1) {
    const gap = list[index] - list[index - 1];
    if (gap >= 0) gaps.push(gap);
  }
  return gaps;
};

export const p95FrameGapMs = (timestamps) => percentileNearestRank(frameGaps(timestamps), 95);

export const longestTaskMs = (loafEntries) => {
  let longest = 0;
  for (const entry of Array.isArray(loafEntries) ? loafEntries : []) {
    const duration =
      typeof entry === 'number' ? entry : entry && typeof entry === 'object' ? entry.duration : NaN;
    const numeric = Number(duration);
    if (Number.isFinite(numeric) && numeric > longest) longest = numeric;
  }
  return longest;
};

export const sumCpuTimeByType = (processInfo) => {
  const entries = Array.isArray(processInfo)
    ? processInfo
    : Array.isArray(processInfo?.processInfo)
      ? processInfo.processInfo
      : [];
  const sums = { browser: 0, gpu: 0, renderer: 0 };
  for (const entry of entries) {
    if (!entry || typeof entry !== 'object') continue;
    const type = String(entry.type ?? '').toLowerCase();
    const cpuTime = Number(entry.cpuTime);
    if (!Number.isFinite(cpuTime)) continue;
    if (type === 'browser') sums.browser += cpuTime;
    else if (type === 'gpu') sums.gpu += cpuTime;
    else if (type === 'renderer') sums.renderer += cpuTime;
  }
  return sums;
};

export const computeCpuMetrics = (processInfoBefore, processInfoAfter, elapsedSeconds) => {
  if (processInfoBefore == null || processInfoAfter == null) {
    return { rendererCpuPct: NA, gpuCpuPct: NA, mainCpuPct: NA };
  }
  const elapsed = Number(elapsedSeconds);
  if (!(elapsed > 0)) throw new RangeError('elapsedSeconds must be positive');
  const before = sumCpuTimeByType(processInfoBefore);
  const after = sumCpuTimeByType(processInfoAfter);
  const percent = (key) => ((after[key] - before[key]) / elapsed) * 100;
  return {
    rendererCpuPct: percent('renderer'),
    gpuCpuPct: percent('gpu'),
    mainCpuPct: percent('browser'),
  };
};

export const aggregateScenario = ({
  scenario,
  elapsedSeconds,
  metricsBefore = [],
  metricsAfter = [],
  frameTimestamps = [],
  loafDurations = [],
  processInfoBefore = null,
  processInfoAfter = null,
}) => {
  const elapsed = Number(elapsedSeconds);
  if (!(elapsed > 0)) throw new RangeError('elapsedSeconds must be positive');
  const mainThread = computeMainThreadMetrics(metricsBefore, metricsAfter, elapsed);
  const cpu = computeCpuMetrics(processInfoBefore, processInfoAfter, elapsed);
  return {
    scenario,
    elapsedSeconds: elapsed,
    taskMsPerSec: mainThread.taskMsPerSec,
    layoutsPerSec: mainThread.layoutsPerSec,
    recalcsPerSec: mainThread.recalcsPerSec,
    // null means "not sampled" (e.g. the hidden scenario runs no page probe),
    // while [] means "sampled with no entries" and stays numeric.
    longestTaskMs: loafDurations === null ? NA : longestTaskMs(loafDurations),
    p95FrameGapMs: frameTimestamps === null ? NA : p95FrameGapMs(frameTimestamps),
    rendererCpuPct: cpu.rendererCpuPct,
    gpuCpuPct: cpu.gpuCpuPct,
    mainCpuPct: cpu.mainCpuPct,
  };
};

/**
 * Probe-aware aggregation: `clean` snapshots come from the metric window with
 * no rAF collector installed, so task/layout/recalc deltas exclude the probe's
 * per-frame cost. `frames.timestamps` comes from a separate rAF-only pass (or
 * null when unsampled, e.g. hidden); metrics recorded by that pass are ignored.
 * `clean.loafDurations` is null when no long-animation-frame observer ran.
 */
export const aggregateProbeAwareScenario = ({ scenario, clean, frames = null }) => {
  const {
    elapsedSeconds,
    metricsBefore = [],
    metricsAfter = [],
    loafDurations = null,
    processInfoBefore = null,
    processInfoAfter = null,
  } = clean ?? {};
  return aggregateScenario({
    scenario,
    elapsedSeconds,
    metricsBefore,
    metricsAfter,
    loafDurations,
    frameTimestamps: frames ? frames.timestamps : null,
    processInfoBefore,
    processInfoAfter,
  });
};

const normalizeResults = (results) => {
  if (Array.isArray(results)) return results;
  if (results && typeof results === 'object') {
    return Object.entries(results).map(([scenario, value]) => ({ scenario, ...value }));
  }
  return [];
};

export const checkBudget = (results, budget) => {
  const list = normalizeResults(results);
  const verdicts = list.map((result) => {
    const scenario = String(result.scenario ?? 'unknown');
    const limits =
      budget && typeof budget === 'object' && !Array.isArray(budget) ? budget[scenario] : null;
    const breaches = [];
    const missing = [];
    if (!limits || typeof limits !== 'object' || Array.isArray(limits)) {
      missing.push({ scenario, metric: '*', reason: 'no budget for scenario' });
      return { scenario, pass: false, breaches, missing };
    }
    for (const metric of BUDGET_METRICS) {
      const threshold = limits[metric];
      // `null` means "not budgeted" for this scenario: skip it entirely, even
      // when the measurement is n/a (e.g. hidden frame gap).
      if (threshold === null) continue;
      if (typeof threshold !== 'number' || !Number.isFinite(threshold)) {
        missing.push({ scenario, metric, reason: 'missing threshold' });
        continue;
      }
      const measured = result[metric];
      if (typeof measured !== 'number' || !Number.isFinite(measured)) {
        missing.push({ scenario, metric, reason: 'missing measurement' });
        continue;
      }
      if (measured > threshold) breaches.push({ scenario, metric, measured, threshold });
    }
    return { scenario, pass: breaches.length === 0 && missing.length === 0, breaches, missing };
  });
  return {
    pass: verdicts.length > 0 && verdicts.every((verdict) => verdict.pass),
    verdicts,
    breaches: verdicts.flatMap((verdict) => verdict.breaches),
    missing: verdicts.flatMap((verdict) => verdict.missing),
  };
};

const formatThreshold = (value) => String(value);

export const formatBudgetReport = (verdict) => {
  const lines = [];
  for (const item of verdict?.verdicts ?? []) {
    lines.push(`${item.pass ? 'PASS' : 'FAIL'} ${item.scenario}`);
    for (const breach of item.breaches ?? []) {
      lines.push(
        `  ${breach.scenario} ${breach.metric}: measured ${formatNumber(breach.measured)} > threshold ${formatThreshold(breach.threshold)}`,
      );
    }
    for (const missing of item.missing ?? []) {
      const subject = missing.metric === '*' ? 'scenario' : missing.metric;
      lines.push(`  ${missing.scenario} ${subject}: ${missing.reason}`);
    }
  }
  return lines.join('\n');
};

const TABLE_COLUMNS = [
  { key: 'scenario', header: 'scenario' },
  { key: 'taskMsPerSec', header: 'task ms/s' },
  { key: 'layoutsPerSec', header: 'layouts/s' },
  { key: 'recalcsPerSec', header: 'recalcs/s' },
  { key: 'longestTaskMs', header: 'longest task ms' },
  { key: 'p95FrameGapMs', header: 'p95 frame gap ms' },
  { key: 'rendererCpuPct', header: 'renderer CPU %' },
  { key: 'gpuCpuPct', header: 'GPU CPU %' },
  { key: 'mainCpuPct', header: 'main CPU %' },
];

export const formatTable = (results) => {
  const list = normalizeResults(results);
  const headers = TABLE_COLUMNS.map((column) => column.header);
  const rows = list.map((result) =>
    TABLE_COLUMNS.map((column, index) =>
      index === 0 ? String(result.scenario ?? '') : formatNumber(result[column.key]),
    ),
  );
  const widths = headers.map((header, index) =>
    Math.max(header.length, ...rows.map((row) => row[index].length)),
  );
  const renderRow = (cells) =>
    cells
      .map((cell, index) =>
        index === 0 ? cell.padEnd(widths[index]) : cell.padStart(widths[index]),
      )
      .join('  ')
      .trimEnd();
  return [renderRow(headers), ...rows.map(renderRow)].join('\n');
};

const parsePort = (raw, label) => {
  const text = String(raw).trim();
  const value = Number(text);
  if (!/^\d+$/.test(text) || !Number.isInteger(value) || value < 1 || value > 65_535) {
    throw new CliUsageError(`${label} must be an integer between 1 and 65535`);
  }
  return value;
};

export const scenariosForOption = (scenario) => {
  const tokens = String(scenario ?? '')
    .split(',')
    .map((token) => token.trim())
    .filter(Boolean);
  if (tokens.length === 0) throw new CliUsageError('--scenario must not be empty');
  const selected = [];
  const add = (name) => {
    if (!selected.includes(name)) selected.push(name);
  };
  for (const token of tokens) {
    if (token === 'all') {
      for (const name of INTERACTIVE_SCENARIOS) add(name);
    } else if (SCENARIOS.includes(token)) {
      add(token);
    } else {
      throw new CliUsageError(
        `--scenario must be ${INTERACTIVE_SCENARIOS.join(', ')}, hidden or all (got "${token}")`,
      );
    }
  }
  return selected;
};

export const parseArgs = (argv = [], env = {}) => {
  const args = [...argv];
  let portFromArgs;
  let target;
  let scenario = DEFAULT_SCENARIO;
  let scenarios = scenariosForOption(DEFAULT_SCENARIO);
  let seconds = DEFAULT_SECONDS;
  let check = false;
  let budget;
  let help = false;

  const readValue = (index, flag) => {
    const token = args[index];
    const equals = token.indexOf('=');
    if (equals !== -1) return { consumed: 0, value: token.slice(equals + 1) };
    const next = args[index + 1];
    if (next === undefined || next.startsWith('--')) {
      throw new CliUsageError(`missing value for ${flag}`);
    }
    return { consumed: 1, value: next };
  };

  for (let index = 0; index < args.length; index += 1) {
    const token = args[index];
    const flag = token.includes('=') ? token.slice(0, token.indexOf('=')) : token;
    switch (flag) {
      case '--port': {
        const { consumed, value } = readValue(index, '--port');
        index += consumed;
        portFromArgs = parsePort(value, '--port');
        break;
      }
      case '--target': {
        const { consumed, value } = readValue(index, '--target');
        index += consumed;
        if (!value) throw new CliUsageError('--target must not be empty');
        target = value;
        break;
      }
      case '--scenario': {
        const { consumed, value } = readValue(index, '--scenario');
        index += consumed;
        scenario = value;
        scenarios = scenariosForOption(value);
        break;
      }
      case '--seconds': {
        const { consumed, value } = readValue(index, '--seconds');
        index += consumed;
        const parsed = Number(value);
        if (!Number.isFinite(parsed) || parsed <= 0) {
          throw new CliUsageError(`--seconds must be a positive number (got "${value}")`);
        }
        seconds = parsed;
        break;
      }
      case '--check': {
        if (token.includes('=')) throw new CliUsageError('--check takes no value');
        check = true;
        break;
      }
      case '--budget': {
        const { consumed, value } = readValue(index, '--budget');
        index += consumed;
        if (!value) throw new CliUsageError('--budget must not be empty');
        budget = path.resolve(process.cwd(), value);
        break;
      }
      case '--help':
      case '-h': {
        help = true;
        break;
      }
      default: {
        throw new CliUsageError(`unknown option: ${token}`);
      }
    }
  }

  let port = portFromArgs;
  if (port === undefined) {
    const rawEnvPort = env?.LOBE_PERF_PORT;
    port =
      rawEnvPort === undefined || String(rawEnvPort).trim() === ''
        ? DEFAULT_PORT
        : parsePort(rawEnvPort, 'LOBE_PERF_PORT');
  }

  return {
    port,
    target,
    scenario,
    scenarios,
    seconds,
    check,
    budget: budget ?? DEFAULT_BUDGET_PATH,
    help,
  };
};

export const selectTarget = (targets, targetSubstring) => {
  const pages = (Array.isArray(targets) ? targets : []).filter(
    (target) =>
      target &&
      target.type === 'page' &&
      typeof target.webSocketDebuggerUrl === 'string' &&
      target.webSocketDebuggerUrl.length > 0,
  );
  if (targetSubstring) {
    return (
      pages.find(
        (target) =>
          (typeof target.url === 'string' && target.url.includes(targetSubstring)) ||
          (typeof target.title === 'string' && target.title.includes(targetSubstring)),
      ) ?? null
    );
  }
  return (
    pages.find(
      (target) => typeof target.url === 'string' && target.url.startsWith(TARGET_URL_PREFIX),
    ) ??
    pages[0] ??
    null
  );
};

// ---------------------------------------------------------------------------
// Live CDP client and measurement
// ---------------------------------------------------------------------------

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

const describeError = (error) => {
  if (!(error instanceof Error)) return String(error);
  const cause = error.cause;
  if (cause instanceof Error && cause.message && cause.message !== error.message) {
    return `${error.message} (${cause.message})`;
  }
  if (cause && typeof cause === 'object' && typeof cause.code === 'string') {
    return `${error.message} (${cause.code})`;
  }
  return error.message;
};

class CdpClient {
  constructor(url, label) {
    this.url = url;
    this.label = label;
    this.socket = null;
    this.nextId = 0;
    this.pending = new Map();
    this.closed = false;
  }

  connect() {
    return new Promise((resolve, reject) => {
      let socket;
      try {
        socket = new WebSocket(this.url);
      } catch (error) {
        reject(new Error(`cannot open ${this.label} CDP socket: ${describeError(error)}`));
        return;
      }
      this.socket = socket;
      let opened = false;
      const timer = setTimeout(() => {
        if (opened) return;
        try {
          socket.close();
        } catch {
          // ignore
        }
        reject(new Error(`timed out opening ${this.label} CDP socket at ${this.url}`));
      }, CDP_CONNECT_TIMEOUT_MS);
      timer.unref?.();

      socket.addEventListener('open', () => {
        if (opened) return;
        opened = true;
        clearTimeout(timer);
        socket.addEventListener('message', (event) => this.handleMessage(event));
        socket.addEventListener('close', () => this.handleClose());
        resolve();
      });
      socket.addEventListener('error', () => {
        if (opened) return;
        clearTimeout(timer);
        reject(new Error(`cannot open ${this.label} CDP socket at ${this.url}`));
      });
      socket.addEventListener('close', () => {
        if (opened) return;
        clearTimeout(timer);
        reject(
          new Error(`cannot open ${this.label} CDP socket at ${this.url}: closed before open`),
        );
      });
    });
  }

  handleMessage(event) {
    let payload;
    try {
      const text =
        typeof event.data === 'string' ? event.data : Buffer.from(event.data).toString('utf8');
      payload = JSON.parse(text);
    } catch {
      return;
    }
    if (payload.id === undefined) return;
    const pending = this.pending.get(payload.id);
    if (!pending) return;
    this.pending.delete(payload.id);
    clearTimeout(pending.timer);
    if (payload.error) {
      const message = payload.error.message || JSON.stringify(payload.error);
      pending.reject(new Error(`${pending.method} failed: ${message}`));
    } else {
      pending.resolve(payload.result ?? {});
    }
  }

  handleClose() {
    this.closed = true;
    this.rejectPending(`${this.label} CDP socket closed`);
  }

  rejectPending(message) {
    for (const [id, pending] of this.pending) {
      clearTimeout(pending.timer);
      pending.reject(new Error(`${pending.method} failed: ${message}`));
      this.pending.delete(id);
    }
  }

  send(method, params = {}) {
    if (!this.socket || this.closed || this.socket.readyState !== 1) {
      return Promise.reject(new Error(`${this.label} CDP socket is not open`));
    }
    const id = (this.nextId += 1);
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        if (!this.pending.has(id)) return;
        this.pending.delete(id);
        reject(new Error(`${method} timed out after ${CDP_CALL_TIMEOUT_MS} ms`));
      }, CDP_CALL_TIMEOUT_MS);
      timer.unref?.();
      this.pending.set(id, { method, reject, resolve, timer });
      try {
        this.socket.send(JSON.stringify({ id, method, params }));
      } catch (error) {
        this.pending.delete(id);
        clearTimeout(timer);
        reject(new Error(`${method} failed to send: ${describeError(error)}`));
      }
    });
  }

  close() {
    this.closed = true;
    this.rejectPending(`${this.label} CDP socket closed`);
    const socket = this.socket;
    this.socket = null;
    if (socket) {
      try {
        socket.close();
      } catch {
        // ignore
      }
    }
  }
}

const fetchJson = async (url) => {
  const response = await fetch(url, { signal: AbortSignal.timeout(HTTP_TIMEOUT_MS) });
  if (!response.ok) throw new Error(`HTTP ${response.status} ${response.statusText}`.trim());
  return response.json();
};

const loadBudget = (filePath) => {
  let text;
  try {
    text = readFileSync(filePath, 'utf8');
  } catch (error) {
    throw new Error(`cannot read budget file ${filePath}: ${describeError(error)}`, {
      cause: error,
    });
  }
  let parsed;
  try {
    parsed = JSON.parse(text);
  } catch (error) {
    throw new Error(`budget file ${filePath} is not valid JSON: ${describeError(error)}`, {
      cause: error,
    });
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error(`budget file ${filePath} must be a JSON object keyed by scenario`);
  }
  return parsed;
};

const evaluatePage = async (page, expression) => {
  const response = await page.send('Runtime.evaluate', {
    expression,
    returnByValue: true,
    awaitPromise: true,
  });
  if (response.exceptionDetails) {
    const details = response.exceptionDetails;
    const description = details.exception?.description || details.text || 'unknown exception';
    throw new Error(`page evaluation failed: ${description}`);
  }
  return response.result?.value;
};

const readProcessInfo = async (browser) => {
  if (!browser) return null;
  try {
    const response = await browser.send('SystemInfo.getProcessInfo');
    return Array.isArray(response.processInfo) ? response.processInfo : [];
  } catch {
    return null;
  }
};

const installProbeExpression = `(() => { const key = ${JSON.stringify(PROBE_KEY)}, prev = globalThis[key]; if (prev && typeof prev.stop === 'function') { try { prev.stop(); } catch {} } const state = { active: true, count: 0, handle: 0 }; const tick = () => { if (!state.active) return; state.count += 1; state.handle = requestAnimationFrame(tick); }; state.handle = requestAnimationFrame(tick); globalThis[key] = { stop: () => { state.active = false; cancelAnimationFrame(state.handle); return state.count; } }; return true; })()`;
const stopProbeExpression = `(() => { const key = ${JSON.stringify(PROBE_KEY)}, probe = globalThis[key]; if (!probe) return 0; delete globalThis[key]; try { return probe.stop(); } catch { return 0; } })()`;

// Frame timestamps come from a separate rAF-only pass; this loop is never
// installed during the clean metric window (see measureCleanWindow).
const installFrameCollectorExpression = `(() => { const key = ${JSON.stringify(COLLECTOR_KEY)}, prev = globalThis[key]; if (prev && typeof prev.stop === 'function') { try { prev.stop(); } catch {} } const state = { active: true, frameTimes: [], rafHandle: 0 }; const tick = (timestamp) => { if (!state.active) return; state.frameTimes.push(timestamp); state.rafHandle = requestAnimationFrame(tick); }; state.rafHandle = requestAnimationFrame(tick); globalThis[key] = { stop: () => { if (state.active) { state.active = false; cancelAnimationFrame(state.rafHandle); } return state.frameTimes.slice(); } }; return true; })()`;
const stopFrameCollectorExpression = `(() => { const key = ${JSON.stringify(COLLECTOR_KEY)}, collector = globalThis[key]; if (!collector) return []; delete globalThis[key]; try { return collector.stop(); } catch { return []; } })()`;

// The long-animation-frame observer stays in the clean window: it has no
// per-frame callback, only entries for tasks >= 50 ms.
const installLoafObserverExpression = `(() => { const key = ${JSON.stringify(LOAF_KEY)}, prev = globalThis[key]; if (prev && typeof prev.stop === 'function') { try { prev.stop(); } catch {} } const state = { active: true, loafDurations: [], observer: null }; try { if (typeof PerformanceObserver === 'function') { const observer = new PerformanceObserver((list) => { for (const entry of list.getEntries()) state.loafDurations.push(entry.duration); }); observer.observe({ type: 'long-animation-frame', buffered: false }); state.observer = observer; } } catch {} globalThis[key] = { stop: () => { if (state.active) { state.active = false; if (state.observer) { try { state.observer.disconnect(); } catch {} } } return state.loafDurations.slice(); } }; return true; })()`;
const stopLoafObserverExpression = `(() => { const key = ${JSON.stringify(LOAF_KEY)}, observer = globalThis[key]; if (!observer) return []; delete globalThis[key]; try { return observer.stop(); } catch { return []; } })()`;

const installStreamingExpression = `(() => {
  const key = ${JSON.stringify(STREAM_KEY)}, prev = globalThis[key];
  if (prev && typeof prev.stop === 'function') { try { prev.stop(); } catch {} }
  const stores = globalThis.__LOBE_STORES, store = stores && typeof stores.chat === 'function' ? stores.chat() : null;
  if (!store) throw new Error('window.__LOBE_STORES.chat() is unavailable (start the app with remote debugging enabled)');
  const context = store.internal_getConversationContext();
  if (!context || !context.agentId) throw new Error('no open conversation to stream into');
  const messageId = 'perf-stream-' + Date.now() + '-' + Math.random().toString(36).slice(2, 8), dispatchContext = { conversationContext: context };
  const state = { active: true, chunks: 0, content: '', timer: 0 };
  const remove = () => { try { store.internal_dispatchMessage({ id: messageId, type: 'deleteMessage' }, dispatchContext); } catch {} };
  globalThis[key] = { stop: () => { if (state.active) { state.active = false; clearTimeout(state.timer); } remove(); return { chars: state.content.length, chunks: state.chunks, messageId }; } };
  store.internal_dispatchMessage({ id: messageId, type: 'createMessage', value: { agentId: context.agentId, content: '', groupId: context.groupId ?? undefined, role: 'assistant', threadId: context.threadId ?? undefined, topicId: context.topicId ?? undefined } }, dispatchContext, { creationOrigin: 'client' });
  const tick = () => { if (!state.active) return; state.chunks += 1; state.content += '**Chunk ' + state.chunks + '** lorem ipsum dolor sit amet.\\n\\n'; store.internal_dispatchMessage({ id: messageId, type: 'updateMessage', value: { content: state.content } }, dispatchContext); state.timer = setTimeout(tick, ${STREAM_INTERVAL_MS}); };
  tick();
  return { agentId: context.agentId, messageId, topicId: context.topicId ?? null };
})()`;
const stopStreamingExpression = `(() => { const key = ${JSON.stringify(STREAM_KEY)}, controller = globalThis[key]; if (!controller) return null; delete globalThis[key]; try { return controller.stop(); } catch { return null; } })()`;

const startWorkingOperationExpression = (operationId) => `(() => {
  const stores = globalThis.__LOBE_STORES, store = stores && typeof stores.chat === 'function' ? stores.chat() : null;
  if (!store) throw new Error('window.__LOBE_STORES.chat() is unavailable (start the app with remote debugging enabled)');
  const agentId = store.activeAgentId, topicId = store.activeTopicId;
  if (!agentId) throw new Error('no open conversation to seed a working operation in');
  const operationId = ${JSON.stringify(operationId)};
  store.startOperation({ context: { agentId, topicId }, metadata: { startTime: Date.now(), turnStartTime: Date.now() }, operationId, type: 'execAgentRuntime' });
  globalThis[${JSON.stringify(WORKING_KEY)}] = operationId;
  return { agentId, operationId, topicId };
})()`;
const completeWorkingOperationExpression = (operationId) => `(() => {
  const key = ${JSON.stringify(WORKING_KEY)}, stores = globalThis.__LOBE_STORES, store = stores && typeof stores.chat === 'function' ? stores.chat() : null;
  const id = globalThis[key] || ${JSON.stringify(operationId)};
  delete globalThis[key];
  if (!store || !store.operations || !store.operations[id]) return false;
  if (store.operations[id].status === 'running') { store.completeOperation(id); return true; }
  return false;
})()`;

const installClickHelperExpression = `(() => {
  const key = ${JSON.stringify(CLICK_HELPER_KEY)};
  const visible = (el) => { if (!el) return false; const r = el.getBoundingClientRect(), s = getComputedStyle(el); return r.width >= 4 && r.height >= 4 && s.display !== 'none' && s.visibility !== 'hidden' && Number(s.opacity) > 0; };
  const center = (el) => { const r = el.getBoundingClientRect(); return { x: Math.round(r.left + r.width / 2), y: Math.round(r.top + r.height / 2) }; };
  const inView = (el) => { if (!visible(el)) return false; const p = center(el); return p.x >= 2 && p.y >= 2 && p.x <= window.innerWidth - 2 && p.y <= window.innerHeight - 2; };
  const clickable = (el) => { if (!el || el.disabled || !inView(el)) return false; const p = center(el), hit = document.elementFromPoint(p.x, p.y); return !!hit && (el === hit || el.contains(hit) || hit.contains(el)); };
  const ports = '[data-assitant-action-bar-portal], [data-assistant-group-action-bar-portal], [data-user-action-bar-portal]';
  globalThis[key] = {
    messageRow() {
      const rows = Array.from(document.querySelectorAll('[data-message-id]')).filter((row) => { const r = row.getBoundingClientRect(); return visible(row) && row.querySelector(ports) && Math.min(r.bottom, window.innerHeight) - Math.max(r.top, 0) >= 24 && r.width >= 80; }).sort((a, b) => { const ra = a.getBoundingClientRect(), rb = b.getBoundingClientRect(); return Math.abs((ra.top + ra.bottom) / 2 - window.innerHeight / 2) - Math.abs((rb.top + rb.bottom) / 2 - window.innerHeight / 2); });
      for (const row of rows) { const r = row.getBoundingClientRect(), top = Math.max(r.top, 8), bottom = Math.min(r.bottom, window.innerHeight - 8), x = Math.min(window.innerWidth - 8, Math.max(8, r.left + Math.min(r.width / 2, 240))); for (const t of [0.5, 0.25, 0.75, 0.1, 0.9]) { const y = top + (bottom - top) * t, hit = document.elementFromPoint(x, y); if (hit && (row === hit || row.contains(hit))) return { x: Math.round(x), y: Math.round(y) }; } }
      return null;
    },
    messageActionMenu() { const host = document.querySelector('[data-singleton-message-action-bar-host]'); if (!host || host.style.display === 'none') return null; const button = Array.from(host.querySelectorAll('button[aria-haspopup="menu"]')).find(clickable); return button ? { ...center(button), expanded: button.getAttribute('aria-expanded') === 'true' } : null; },
    accordionToggle() { let buttons = Array.from(document.querySelectorAll('[data-message-id] button.lobe-accordion__trigger[aria-expanded]')).filter(clickable); if (buttons.length === 0) buttons = Array.from(document.querySelectorAll('[data-message-id] button[aria-expanded]')).filter(clickable); return buttons[0] ? { ...center(buttons[0]), expanded: buttons[0].getAttribute('aria-expanded') === 'true' } : null; },
    sidebarTab(key) { const tabs = Array.from(document.querySelectorAll('button[data-tab-key]')).filter(clickable); if (key !== undefined) { const match = tabs.find((b) => b.dataset.tabKey === key); return match ? { ...center(match), key: match.dataset.tabKey } : null; } if (tabs.length < 2) return null; const active = tabs.find((b) => b.getAttribute('aria-pressed') === 'true'), other = tabs.find((b) => b.getAttribute('aria-pressed') !== 'true'); return active && other ? { active: { ...center(active), key: active.dataset.tabKey }, other: { ...center(other), key: other.dataset.tabKey } } : null; },
    openMenu() { return Array.from(document.querySelectorAll('[role="menu"]')).some(visible); },
  };
  return true;
})()`;
const removeClickHelperExpression = `(() => { const key = ${JSON.stringify(CLICK_HELPER_KEY)}, had = !!globalThis[key]; delete globalThis[key]; return had; })()`;

const STATUS_TRAY_EXPRESSION = `(() => {
  const glyph = document.querySelector('svg[viewBox="0 0 16 16"] circle[stroke-dasharray="9 18"]');
  if (!glyph) return false;
  const rect = glyph.getBoundingClientRect();
  const style = getComputedStyle(glyph);
  return rect.width > 0 && rect.height > 0 && style.display !== 'none' && style.visibility !== 'hidden';
})()`;

const VIEWPORT_CENTER_EXPRESSION = `(() => ({
  x: Math.round(window.innerWidth / 2),
  y: Math.round(window.innerHeight / 2),
}))()`;

const VISIBILITY_ERROR =
  'The desktop window is not painting, so the measurement was refused. ' +
  'Bring the LobeHub Desktop window to the front and keep it visible and focused, then rerun.';

const ensurePainting = async (page) => {
  await evaluatePage(page, installProbeExpression);
  await sleep(PREFLIGHT_DURATION_MS);
  let frames;
  try {
    frames = await evaluatePage(page, stopProbeExpression);
  } catch (error) {
    throw new Error(`page did not answer the visibility probe (${describeError(error)})`, {
      cause: error,
    });
  }
  if (!(Number(frames) >= PREFLIGHT_MIN_FRAMES)) throw new Error(VISIBILITY_ERROR);
};

const readViewportCenter = async (page) => {
  const center = await evaluatePage(page, VIEWPORT_CENTER_EXPRESSION);
  if (
    !center ||
    !Number.isFinite(Number(center.x)) ||
    !Number.isFinite(Number(center.y)) ||
    Number(center.x) <= 0 ||
    Number(center.y) <= 0
  ) {
    throw new Error('cannot read a valid viewport centre from the page');
  }
  return { x: Math.round(Number(center.x)), y: Math.round(Number(center.y)) };
};

const driveScroll = async (page, center, seconds) => {
  const durationMs = seconds * 1000;
  const startedAt = performance.now();
  for (let tick = 0; tick * SCROLL_INTERVAL_MS < durationMs; tick += 1) {
    const targetOffset = tick * SCROLL_INTERVAL_MS;
    const wait = targetOffset - (performance.now() - startedAt);
    if (wait > 0) await sleep(wait);
    const direction = Math.floor(targetOffset / SCROLL_DIRECTION_PERIOD_MS) % 2 === 0 ? -1 : 1;
    await page.send('Input.dispatchMouseEvent', {
      type: 'mouseWheel',
      x: center.x,
      y: center.y,
      deltaX: 0,
      deltaY: direction * SCROLL_DELTA_Y,
      modifiers: 0,
    });
  }
};

const MOUSE_PRESSED = { button: 'left', buttons: 1, clickCount: 1, type: 'mousePressed' };
const MOUSE_RELEASED = { button: 'left', buttons: 0, clickCount: 1, type: 'mouseReleased' };
const ESCAPE_KEY = {
  code: 'Escape',
  key: 'Escape',
  nativeVirtualKeyCode: 27,
  windowsVirtualKeyCode: 27,
};

const mouseEvent = (page, params) => page.send('Input.dispatchMouseEvent', params);
const mouseMove = (page, point) =>
  mouseEvent(page, { button: 'none', buttons: 0, type: 'mouseMoved', ...point });
const clickAt = async (page, point) => {
  await mouseMove(page, point);
  await mouseEvent(page, { ...MOUSE_PRESSED, ...point });
  await mouseEvent(page, { ...MOUSE_RELEASED, ...point });
};
const pressEscape = async (page) => {
  for (const type of ['keyDown', 'keyUp'])
    await page.send('Input.dispatchKeyEvent', { ...ESCAPE_KEY, type });
};
const quiet = async (fn) => {
  try {
    await fn();
  } catch {
    // cleanup failures must not mask the measurement result
  }
};
const callClickHelper = (page, method, ...args) =>
  evaluatePage(
    page,
    `(() => { const h = globalThis[${JSON.stringify(CLICK_HELPER_KEY)}]; return h ? h.${method}(${args.map((arg) => JSON.stringify(arg)).join(', ')}) : null; })()`,
  );

const clickMessageAction = async (page) => {
  const row = await callClickHelper(page, 'messageRow');
  if (!row) return;
  await mouseMove(page, row);
  await sleep(120);
  const trigger = await callClickHelper(page, 'messageActionMenu');
  if (!trigger) return;
  await clickAt(page, trigger);
  await sleep(CLICK_ACTION_PAUSE_MS);
  if (trigger.expanded) return;
  await clickAt(page, (await callClickHelper(page, 'messageActionMenu')) ?? trigger);
  await sleep(CLICK_ACTION_PAUSE_MS);
  if (await callClickHelper(page, 'openMenu')) {
    await pressEscape(page);
    await sleep(CLICK_STEP_GAP_MS);
  }
};

const clickAccordionToggle = async (page) => {
  const trigger = await callClickHelper(page, 'accordionToggle');
  if (!trigger) return;
  await clickAt(page, trigger);
  await sleep(CLICK_ACTION_PAUSE_MS);
  await clickAt(page, trigger);
  await sleep(CLICK_ACTION_PAUSE_MS);
};

const clickSidebarTab = async (page) => {
  const tabs = await callClickHelper(page, 'sidebarTab');
  if (!tabs) return;
  await clickAt(page, tabs.other);
  await sleep(CLICK_ACTION_PAUSE_MS);
  await clickAt(page, (await callClickHelper(page, 'sidebarTab', tabs.active.key)) ?? tabs.active);
  await sleep(CLICK_ACTION_PAUSE_MS);
};

const driveClicks = async (page, durationMs) => {
  const steps = [clickMessageAction, clickAccordionToggle, clickSidebarTab];
  const deadline = performance.now() + durationMs;
  try {
    await evaluatePage(page, installClickHelperExpression);
    for (let index = 0; performance.now() < deadline; index += 1) {
      await steps[index % steps.length](page);
      const remaining = deadline - performance.now();
      if (remaining > 0) await sleep(Math.min(CLICK_STEP_GAP_MS, remaining));
    }
  } finally {
    await quiet(async () => {
      await mouseMove(page, { x: 2, y: 2 });
      await sleep(80);
      if (await callClickHelper(page, 'openMenu')) await pressEscape(page);
    });
    await quiet(() => evaluatePage(page, removeClickHelperExpression));
  }
};

const waitForStatusTray = async (page) => {
  const deadline = performance.now() + STATUS_TRAY_TIMEOUT_MS;
  while (performance.now() < deadline) {
    if (await evaluatePage(page, STATUS_TRAY_EXPRESSION)) return;
    await sleep(50);
  }
  throw new Error('status tray did not appear after seeding a running operation');
};

const runPhase = async (durationMs, drive) => {
  const startedAt = performance.now();
  await drive(durationMs);
  const remaining = durationMs - (performance.now() - startedAt);
  if (remaining > 0) await sleep(remaining);
  return startedAt;
};

// Frame gaps come from a separate rAF-only sampling pass whose metrics are
// discarded; the clean metric window never has the rAF collector installed.
const sampleFrameTimestamps = async (page, durationMs, drive) => {
  await evaluatePage(page, installFrameCollectorExpression);
  try {
    await runPhase(durationMs, drive);
    const timestamps = await evaluatePage(page, stopFrameCollectorExpression);
    return Array.isArray(timestamps) ? timestamps : [];
  } catch (error) {
    await quiet(() => evaluatePage(page, stopFrameCollectorExpression));
    throw error;
  }
};

const measureCleanWindow = async ({ browser, page, seconds, drive }) => {
  await evaluatePage(page, installLoafObserverExpression);
  try {
    const processInfoBefore = await readProcessInfo(browser);
    const metricsBefore = await page.send('Performance.getMetrics');
    const startedAt = await runPhase(seconds * 1000, drive);
    const endedAt = performance.now();
    const metricsAfter = await page.send('Performance.getMetrics');
    const processInfoAfter = await readProcessInfo(browser);
    const loafDurations = await evaluatePage(page, stopLoafObserverExpression);
    const clean = {
      elapsedSeconds: (endedAt - startedAt) / 1000,
      loafDurations: Array.isArray(loafDurations) ? loafDurations : [],
      metricsAfter: metricsAfter.metrics,
      metricsBefore: metricsBefore.metrics,
      processInfoAfter,
      processInfoBefore,
    };
    return clean;
  } catch (error) {
    await quiet(() => evaluatePage(page, stopLoafObserverExpression));
    throw error;
  }
};

const measureHiddenScenario = async ({ browser, page, seconds }) => {
  const processInfoBefore = await readProcessInfo(browser);
  const metricsBefore = await page.send('Performance.getMetrics');
  const startedAt = await runPhase(seconds * 1000, sleep);
  const endedAt = performance.now();
  const metricsAfter = await page.send('Performance.getMetrics');
  const processInfoAfter = await readProcessInfo(browser);
  const clean = {
    elapsedSeconds: (endedAt - startedAt) / 1000,
    loafDurations: null,
    metricsAfter: metricsAfter.metrics,
    metricsBefore: metricsBefore.metrics,
    processInfoAfter,
    processInfoBefore,
  };
  return aggregateProbeAwareScenario({ scenario: 'hidden', clean, frames: null });
};

const createScenarioSession = async ({ page, scenario }) => {
  const idle = { cleanup: async () => {}, drive: (ms) => sleep(ms) };
  if (scenario === 'streaming') {
    const stop = () => quiet(() => evaluatePage(page, stopStreamingExpression));
    try {
      await evaluatePage(page, installStreamingExpression);
    } catch (error) {
      await stop();
      throw error;
    }
    return { ...idle, cleanup: stop };
  }
  if (scenario === 'working') {
    const operationId = `op_perf_${Date.now()}_${Math.random().toString(36).slice(2, 8)}`;
    const complete = () =>
      quiet(() => evaluatePage(page, completeWorkingOperationExpression(operationId)));
    try {
      await evaluatePage(page, startWorkingOperationExpression(operationId));
      await waitForStatusTray(page);
    } catch (error) {
      await complete();
      throw error;
    }
    return { ...idle, cleanup: complete };
  }
  if (scenario === 'click') return { ...idle, drive: (ms) => driveClicks(page, ms) };
  if (scenario === 'scroll') {
    const center = await readViewportCenter(page);
    return { ...idle, drive: (ms) => driveScroll(page, center, ms / 1000) };
  }
  return idle;
};

const measureScenario = async ({ browser, page, scenario, seconds }) => {
  if (scenario === 'hidden') return measureHiddenScenario({ browser, page, seconds });
  const session = await createScenarioSession({ page, scenario });
  try {
    const drive = (ms) => session.drive(ms);
    const frameMs = Math.min(FRAME_SAMPLE_MAX_SECONDS, seconds) * 1000;
    const frameTimestamps = await sampleFrameTimestamps(page, frameMs, drive);
    const clean = await measureCleanWindow({ browser, page, seconds, drive });
    return aggregateProbeAwareScenario({
      scenario,
      clean,
      frames: { timestamps: frameTimestamps },
    });
  } finally {
    await session.cleanup();
  }
};

const run = async (argv, env) => {
  const options = parseArgs(argv, env);
  if (options.help) {
    console.log(USAGE);
    return 0;
  }

  let budget = null;
  if (options.check) budget = loadBudget(options.budget);

  const baseUrl = `http://127.0.0.1:${options.port}`;
  let targets;
  try {
    targets = await fetchJson(`${baseUrl}/json`);
  } catch (error) {
    throw new Error(
      `cannot reach the desktop app's remote debugging port at ${baseUrl}/json (${describeError(error)}). ` +
        `Is the app running with --remote-debugging-port=${options.port}?`,
      { cause: error },
    );
  }
  if (!Array.isArray(targets)) {
    throw new Error(`unexpected response from ${baseUrl}/json: expected a JSON array of targets`);
  }
  const target = selectTarget(targets, options.target);
  if (!target) {
    const reason = options.target
      ? `no page target whose URL or title contains "${options.target}"`
      : 'no app://renderer page target found';
    throw new Error(`cannot find a page target at ${baseUrl}/json: ${reason}`);
  }

  const page = new CdpClient(target.webSocketDebuggerUrl, 'page');
  let browser = null;
  try {
    try {
      await page.connect();
    } catch (error) {
      throw new Error(
        `cannot attach to page target ${target.url ?? target.id}: ${describeError(error)}`,
        { cause: error },
      );
    }

    try {
      const version = await fetchJson(`${baseUrl}/json/version`);
      if (typeof version?.webSocketDebuggerUrl === 'string' && version.webSocketDebuggerUrl) {
        const candidate = new CdpClient(version.webSocketDebuggerUrl, 'browser');
        try {
          await candidate.connect();
          browser = candidate;
        } catch {
          browser = null;
        }
      }
    } catch {
      browser = null;
    }

    try {
      await page.send('Performance.enable');
    } catch (error) {
      throw new Error(
        `Performance domain is unavailable on the page target (${describeError(error)})`,
        { cause: error },
      );
    }

    const results = [];
    let paintingChecked = false;
    for (const scenario of options.scenarios) {
      // Hidden must run without painting (inactive workspace / hidden window);
      // every visible scenario keeps the painting preflight.
      if (scenario !== 'hidden' && !paintingChecked) {
        await ensurePainting(page);
        paintingChecked = true;
      }
      const result = await measureScenario({ browser, page, scenario, seconds: options.seconds });
      results.push(result);
    }

    console.log(formatTable(results));
    let exitCode = 0;
    if (options.check) {
      const verdict = checkBudget(results, budget);
      console.log(formatBudgetReport(verdict));
      if (!verdict.pass) exitCode = 1;
    }
    return exitCode;
  } finally {
    page.close();
    if (browser) browser.close();
  }
};

const main = async () => {
  let code = 0;
  try {
    code = await run(process.argv.slice(2), process.env);
  } catch (error) {
    if (error instanceof CliUsageError) {
      console.error(`ERROR: ${error.message}\n\n${USAGE}`);
      code = 2;
    } else {
      console.error(`ERROR: ${describeError(error)}`);
      code = 1;
    }
  }
  process.exitCode = code;
};

const isMainModule = () => {
  const entry = process.argv[1];
  if (!entry) return false;
  try {
    return pathToFileURL(realpathSync(entry)).href === import.meta.url;
  } catch {
    return pathToFileURL(path.resolve(entry)).href === import.meta.url;
  }
};

if (isMainModule()) {
  void main();
}
