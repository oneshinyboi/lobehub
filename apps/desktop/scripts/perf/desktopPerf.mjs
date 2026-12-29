#!/usr/bin/env node
/**
 * CDP-driven performance harness for the running LobeHub Desktop app.
 *
 * Usage:
 *   node apps/desktop/scripts/perf/desktopPerf.mjs [--port N] [--target SUBSTR]
 *     [--scenario idle|scroll|all] [--seconds N] [--check] [--budget FILE]
 *
 * The harness attaches to the already-running Electron app over its remote
 * debugging port (`http://127.0.0.1:<port>/json`). It measures the renderer main
 * thread from `Performance.getMetrics`, long tasks from a `long-animation-frame`
 * PerformanceObserver, frame gaps from `requestAnimationFrame` timestamps, and
 * per-process CPU from `SystemInfo.getProcessInfo` on the browser socket.
 *
 * Everything up to the live CDP client is a pure function so the aggregation,
 * percentile, budget-check and table code can be imported and unit-tested
 * without a running app. Importing this module opens no socket.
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
export const SCENARIOS = ['idle', 'scroll'];

const DEFAULT_PORT = 9222;
const DEFAULT_SECONDS = 5;
const DEFAULT_SCENARIO = 'all';
const TARGET_URL_PREFIX = 'app://renderer';

const PREFLIGHT_DURATION_MS = 300;
const PREFLIGHT_MIN_FRAMES = 2;

const SCROLL_INTERVAL_MS = 100;
const SCROLL_DIRECTION_PERIOD_MS = 1000;
const SCROLL_DELTA_Y = 150;

const HTTP_TIMEOUT_MS = 5000;
const CDP_CALL_TIMEOUT_MS = 15_000;
const CDP_CONNECT_TIMEOUT_MS = 5000;

const PROBE_KEY = '__lobeDesktopPerfProbe__';
const COLLECTOR_KEY = '__lobeDesktopPerfCollector__';

const USAGE = `Usage: node apps/desktop/scripts/perf/desktopPerf.mjs [options]

Options:
  --port N          remote debugging port (default: $LOBE_PERF_PORT, then ${DEFAULT_PORT})
  --target SUBSTR   attach to the page target whose URL or title contains SUBSTR
  --scenario NAME   idle | scroll | all (default: ${DEFAULT_SCENARIO})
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
    longestTaskMs: longestTaskMs(loafDurations),
    p95FrameGapMs: p95FrameGapMs(frameTimestamps),
    rendererCpuPct: cpu.rendererCpuPct,
    gpuCpuPct: cpu.gpuCpuPct,
    mainCpuPct: cpu.mainCpuPct,
  };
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

const formatThreshold = (value) =>
  typeof value === 'number' && Number.isFinite(value) ? String(value) : String(value);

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

export const scenariosForOption = (scenario) => (scenario === 'all' ? [...SCENARIOS] : [scenario]);

export const parseArgs = (argv = [], env = {}) => {
  const args = [...argv];
  let portFromArgs;
  let target;
  let scenario = DEFAULT_SCENARIO;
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
        if (!['all', 'idle', 'scroll'].includes(value)) {
          throw new CliUsageError(`--scenario must be idle, scroll or all (got "${value}")`);
        }
        scenario = value;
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
    scenarios: scenariosForOption(scenario),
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

const installProbeExpression = `(() => {
  const key = ${JSON.stringify(PROBE_KEY)};
  const previous = globalThis[key];
  if (previous && typeof previous.stop === 'function') {
    try { previous.stop(); } catch {}
  }
  const state = { active: true, count: 0, handle: 0 };
  const tick = () => {
    if (!state.active) return;
    state.count += 1;
    state.handle = requestAnimationFrame(tick);
  };
  state.handle = requestAnimationFrame(tick);
  globalThis[key] = {
    stop: () => {
      state.active = false;
      cancelAnimationFrame(state.handle);
      return state.count;
    },
  };
  return true;
})()`;

const stopProbeExpression = `(() => {
  const key = ${JSON.stringify(PROBE_KEY)};
  const probe = globalThis[key];
  if (!probe) return 0;
  delete globalThis[key];
  try { return probe.stop(); } catch { return 0; }
})()`;

const installCollectorExpression = `(() => {
  const key = ${JSON.stringify(COLLECTOR_KEY)};
  const previous = globalThis[key];
  if (previous && typeof previous.stop === 'function') {
    try { previous.stop(); } catch {}
  }
  const state = { active: true, frameTimes: [], loafDurations: [], observer: null, rafHandle: 0 };
  const tick = (timestamp) => {
    if (!state.active) return;
    state.frameTimes.push(timestamp);
    state.rafHandle = requestAnimationFrame(tick);
  };
  state.rafHandle = requestAnimationFrame(tick);
  try {
    if (typeof PerformanceObserver === 'function') {
      const observer = new PerformanceObserver((list) => {
        for (const entry of list.getEntries()) state.loafDurations.push(entry.duration);
      });
      observer.observe({ type: 'long-animation-frame', buffered: false });
      state.observer = observer;
    }
  } catch {}
  globalThis[key] = {
    stop: () => {
      if (state.active) {
        state.active = false;
        cancelAnimationFrame(state.rafHandle);
        if (state.observer) {
          try { state.observer.disconnect(); } catch {}
        }
      }
      return { frameTimes: state.frameTimes.slice(), loafDurations: state.loafDurations.slice() };
    },
  };
  return true;
})()`;

const stopCollectorExpression = `(() => {
  const key = ${JSON.stringify(COLLECTOR_KEY)};
  const collector = globalThis[key];
  if (!collector) return { frameTimes: [], loafDurations: [] };
  delete globalThis[key];
  try { return collector.stop(); } catch { return { frameTimes: [], loafDurations: [] }; }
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

const measureScenario = async ({ browser, page, scenario, seconds }) => {
  const center = scenario === 'scroll' ? await readViewportCenter(page) : null;
  await evaluatePage(page, installCollectorExpression);
  try {
    const processInfoBefore = await readProcessInfo(browser);
    const metricsBefore = await page.send('Performance.getMetrics');
    const startedAt = performance.now();
    const durationMs = seconds * 1000;
    if (scenario === 'scroll') {
      await Promise.all([sleep(durationMs), driveScroll(page, center, seconds)]);
    } else {
      await sleep(durationMs);
    }
    const endedAt = performance.now();
    const metricsAfter = await page.send('Performance.getMetrics');
    const processInfoAfter = await readProcessInfo(browser);
    const collected = await evaluatePage(page, stopCollectorExpression);
    const elapsedSeconds = (endedAt - startedAt) / 1000;
    return aggregateScenario({
      scenario,
      elapsedSeconds,
      metricsBefore: metricsBefore.metrics,
      metricsAfter: metricsAfter.metrics,
      frameTimestamps: collected?.frameTimes ?? [],
      loafDurations: collected?.loafDurations ?? [],
      processInfoBefore,
      processInfoAfter,
    });
  } catch (error) {
    try {
      await evaluatePage(page, stopCollectorExpression);
    } catch {
      // ignore cleanup failures
    }
    throw error;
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

    await ensurePainting(page);

    const results = [];
    for (const scenario of options.scenarios) {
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
