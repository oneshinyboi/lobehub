import { describe, expect, it } from 'vitest';

import {
  aggregateScenario,
  checkBudget,
  computeCpuMetrics,
  computeMainThreadMetrics,
  formatBudgetReport,
  formatTable,
  frameGaps,
  longestTaskMs,
  p95FrameGapMs,
  parseArgs,
  percentileNearestRank,
  selectTarget,
  sumCpuTimeByType,
} from '../perf/desktopPerf.mjs';

const metrics = (taskDuration, layoutCount, recalcs) => [
  { name: 'TaskDuration', value: taskDuration },
  { name: 'LayoutCount', value: layoutCount },
  { name: 'RecalcStyleCount', value: recalcs },
];

const processInfo = (renderer, gpu, browser, utility = 0) => [
  { cpuTime: renderer, id: 10, type: 'renderer' },
  { cpuTime: gpu, id: 11, type: 'GPU' },
  { cpuTime: browser, id: 12, type: 'browser' },
  { cpuTime: utility, id: 13, type: 'utility' },
];

describe('percentiles and frame gaps', () => {
  it('computes the nearest-rank p95 on known samples', () => {
    expect(
      percentileNearestRank(
        Array.from({ length: 20 }, (_, i) => i + 1),
        95,
      ),
    ).toBe(19);
    expect(percentileNearestRank([1, 2, 3, 4, 5, 6, 7, 8, 9, 100], 95)).toBe(100);
    expect(percentileNearestRank([], 95)).toBe(0);
  });

  it('turns consecutive requestAnimationFrame timestamps into gaps and takes p95', () => {
    const timestamps = [
      0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120, 130, 140, 150, 160, 170, 180, 190, 250,
    ];
    // 20 gaps: 19 × 10 ms + one 60 ms gap. Rank ceil(0.95 × 20) = 19 → 19th smallest = 10 ms.
    expect(frameGaps(timestamps)).toHaveLength(20);
    expect(frameGaps(timestamps)).toContain(60);
    expect(p95FrameGapMs(timestamps)).toBe(10);

    // 10 gaps with one big outlier: rank ceil(0.95 × 10) = 10 → the outlier.
    const withOutlier = [0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 190];
    expect(p95FrameGapMs(withOutlier)).toBe(100);
    expect(p95FrameGapMs([])).toBe(0);
    expect(p95FrameGapMs([100])).toBe(0);
  });
});

describe('aggregation', () => {
  it('aggregates snapshots, rAF frames, LoAF entries and process CPU into one scenario row', () => {
    const frameTimestamps = [
      0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100, 110, 120, 130, 140, 150, 160, 170, 180, 190, 250,
    ];
    const result = aggregateScenario({
      elapsedSeconds: 2,
      frameTimestamps,
      loafDurations: [{ duration: 42 }, 96, { duration: 51 }],
      metricsAfter: metrics(1.25, 120, 65),
      metricsBefore: metrics(1, 100, 50),
      processInfoAfter: processInfo(21, 5.3, 10.1, 5000),
      processInfoBefore: processInfo(20, 5, 10, 1000),
      scenario: 'scroll',
    });

    expect(result.scenario).toBe('scroll');
    expect(result.elapsedSeconds).toBe(2);
    expect(result.taskMsPerSec).toBe(125); // 0.25 s × 1000 / 2 s
    expect(result.layoutsPerSec).toBe(10); // 20 / 2
    expect(result.recalcsPerSec).toBe(7.5); // 15 / 2
    expect(result.longestTaskMs).toBe(96);
    expect(result.p95FrameGapMs).toBe(10);
    expect(result.rendererCpuPct).toBeCloseTo(50, 10); // 1 s / 2 s × 100
    expect(result.gpuCpuPct).toBeCloseTo(15, 10); // 0.3 s / 2 s × 100
    expect(result.mainCpuPct).toBeCloseTo(5, 10); // 0.1 s / 2 s × 100
  });

  it('sums CPU time by process type and ignores unrelated process types', () => {
    expect(
      sumCpuTimeByType([
        { cpuTime: 1, type: 'renderer' },
        { cpuTime: 2.5, type: 'renderer' },
        { cpuTime: 3, type: 'GPU' },
        { cpuTime: 1.5, type: 'gpu' },
        { cpuTime: 4, type: 'browser' },
        { cpuTime: 50, type: 'utility' },
      ]),
    ).toEqual({ browser: 4, gpu: 4.5, renderer: 3.5 });
  });

  it('reports n/a CPU cells and zero main-thread work when inputs are empty', () => {
    const result = aggregateScenario({
      elapsedSeconds: 1,
      metricsAfter: metrics(0, 0, 0),
      metricsBefore: metrics(0, 0, 0),
      scenario: 'idle',
    });
    expect(result.taskMsPerSec).toBe(0);
    expect(result.layoutsPerSec).toBe(0);
    expect(result.recalcsPerSec).toBe(0);
    expect(result.longestTaskMs).toBe(0);
    expect(result.p95FrameGapMs).toBe(0);
    expect(result.rendererCpuPct).toBe('n/a');
    expect(result.gpuCpuPct).toBe('n/a');
    expect(result.mainCpuPct).toBe('n/a');
    expect(longestTaskMs([])).toBe(0);
    expect(computeCpuMetrics(null, processInfo(1, 1, 1), 1).rendererCpuPct).toBe('n/a');
  });

  it('computes main-thread rates from Performance.getMetrics snapshots', () => {
    expect(computeMainThreadMetrics(metrics(1, 10, 20), metrics(1.5, 15, 26), 2)).toEqual({
      layoutsPerSec: 2.5,
      recalcsPerSec: 3,
      taskMsPerSec: 250,
    });
  });
});

describe('budget check', () => {
  const results = [
    {
      gpuCpuPct: 1,
      layoutsPerSec: 0.2,
      longestTaskMs: 0,
      mainCpuPct: 0.5,
      p95FrameGapMs: 6,
      recalcsPerSec: 0.5,
      rendererCpuPct: 1,
      scenario: 'idle',
      taskMsPerSec: 2,
    },
    {
      gpuCpuPct: 10,
      layoutsPerSec: 20,
      longestTaskMs: 120,
      mainCpuPct: 2,
      p95FrameGapMs: 45,
      recalcsPerSec: 50,
      rendererCpuPct: 50,
      scenario: 'scroll',
      taskMsPerSec: 300,
    },
  ];

  const budget = {
    idle: {
      layoutsPerSec: 5,
      longestTaskMs: 50,
      p95FrameGapMs: 25,
      recalcsPerSec: 5,
      taskMsPerSec: 4,
    },
    scroll: {
      layoutsPerSec: 40,
      longestTaskMs: 250,
      p95FrameGapMs: 90,
      recalcsPerSec: 100,
      taskMsPerSec: 600,
    },
  };

  it('passes when every measured scenario is within budget', () => {
    const verdict = checkBudget(results, budget);
    expect(verdict.pass).toBe(true);
    expect(verdict.breaches).toEqual([]);
    expect(verdict.verdicts.map((item) => [item.scenario, item.pass])).toEqual([
      ['idle', true],
      ['scroll', true],
    ]);
    expect(formatBudgetReport(verdict)).toBe('PASS idle\nPASS scroll');
  });

  it('fails and names the scenario, metric, measured value and threshold of a breach', () => {
    const strictScroll = {
      ...budget,
      scroll: { ...budget.scroll, p95FrameGapMs: 0.001 },
    };
    const verdict = checkBudget(results, strictScroll);
    expect(verdict.pass).toBe(false);
    expect(verdict.breaches).toEqual([
      { measured: 45, metric: 'p95FrameGapMs', scenario: 'scroll', threshold: 0.001 },
    ]);
    expect(verdict.verdicts.map((item) => [item.scenario, item.pass])).toEqual([
      ['idle', true],
      ['scroll', false],
    ]);

    const report = formatBudgetReport(verdict);
    expect(report).toContain('PASS idle');
    expect(report).toContain('FAIL scroll');
    expect(report).toContain('scroll p95FrameGapMs: measured 45 > threshold 0.001');
  });

  it('fails when a measured scenario has no budget entry', () => {
    const verdict = checkBudget(results, { idle: budget.idle });
    expect(verdict.pass).toBe(false);
    expect(verdict.verdicts.find((item) => item.scenario === 'scroll').missing).toEqual([
      { metric: '*', reason: 'no budget for scenario', scenario: 'scroll' },
    ]);
  });
});

describe('table formatting', () => {
  const rows = [
    {
      gpuCpuPct: 0,
      layoutsPerSec: 0.04,
      longestTaskMs: 0,
      mainCpuPct: 0.44,
      p95FrameGapMs: 5.55,
      recalcsPerSec: 1.26,
      rendererCpuPct: 1.24,
      scenario: 'idle',
      taskMsPerSec: 12.345,
    },
    {
      gpuCpuPct: 11.44,
      layoutsPerSec: 24.5,
      longestTaskMs: 86.5,
      mainCpuPct: 2.64,
      p95FrameGapMs: 43.25,
      recalcsPerSec: 41.04,
      rendererCpuPct: 70.1,
      scenario: 'scroll',
      taskMsPerSec: 321.09,
    },
  ];

  it('prints a plain-text header naming every metric and its unit, and one row per scenario', () => {
    const table = formatTable(rows);
    const lines = table.split('\n');
    expect(lines).toHaveLength(3);

    for (const header of [
      'scenario',
      'task ms/s',
      'layouts/s',
      'recalcs/s',
      'longest task ms',
      'p95 frame gap ms',
      'renderer CPU %',
      'GPU CPU %',
      'main CPU %',
    ]) {
      expect(lines[0]).toContain(header);
    }

    expect(lines[1]).toMatch(/^idle\s+/);
    expect(lines[2]).toMatch(/^scroll\s+/);

    // Values are present, rounded to at most one decimal.
    expect(lines[1]).toContain('12.3');
    expect(lines[1]).toContain('1.3');
    expect(lines[1]).toContain('5.6');
    expect(lines[2]).toContain('321.1');
    expect(lines[2]).toContain('24.5');
    expect(lines[2]).toContain('86.5');
    expect(lines[2]).toContain('43.3');
    expect(lines[2]).toContain('70.1');
    expect(table).not.toMatch(/\.\d{2,}/);
    // No ANSI colour escapes: readable on a terminal without colour.
    const escape = String.fromCharCode(27);
    expect(table.includes(`${escape}[`)).toBe(false);
  });

  it('prints n/a for unavailable CPU cells', () => {
    const table = formatTable([
      { ...rows[0], gpuCpuPct: 'n/a', mainCpuPct: 'n/a', rendererCpuPct: 'n/a' },
    ]);
    expect(table).toContain('n/a');
    expect(table.split('\n')).toHaveLength(2);
  });
});

describe('argument and target handling', () => {
  it('parses options, defaults the port from the environment and rejects bad values', () => {
    expect(parseArgs([], {})).toMatchObject({
      check: false,
      port: 9222,
      scenario: 'all',
      scenarios: ['idle', 'scroll'],
      seconds: 5,
    });
    expect(parseArgs([], { LOBE_PERF_PORT: '9333' })).toMatchObject({ port: 9333 });
    expect(
      parseArgs(
        [
          '--port',
          '9334',
          '--target',
          'agent',
          '--scenario',
          'scroll',
          '--seconds',
          '2.5',
          '--check',
          '--budget',
          '/tmp/budget.json',
        ],
        { LOBE_PERF_PORT: '9333' },
      ),
    ).toMatchObject({
      budget: '/tmp/budget.json',
      check: true,
      port: 9334,
      scenario: 'scroll',
      scenarios: ['scroll'],
      seconds: 2.5,
      target: 'agent',
    });
    expect(parseArgs(['--scenario=idle'], {})).toMatchObject({
      scenario: 'idle',
      scenarios: ['idle'],
    });
    expect(() => parseArgs(['--scenario', 'bogus'], {})).toThrow(/scenario/);
    expect(() => parseArgs(['--unknown'], {})).toThrow(/unknown option/);
    expect(() => parseArgs([], { LOBE_PERF_PORT: 'not-a-port' })).toThrow(/LOBE_PERF_PORT/);
  });

  it('prefers the app://renderer page target and honours an explicit substring', () => {
    const targets = [
      {
        title: 'Other',
        type: 'page',
        url: 'https://example.com/page',
        webSocketDebuggerUrl: 'ws://a',
      },
      {
        title: 'LobeHub',
        type: 'page',
        url: 'app://renderer/agent/agt_1/tpc_1',
        webSocketDebuggerUrl: 'ws://b',
      },
      {
        title: 'LobeHub',
        type: 'background_page',
        url: 'app://renderer/bg',
        webSocketDebuggerUrl: 'ws://c',
      },
    ];
    expect(selectTarget(targets).url).toBe('app://renderer/agent/agt_1/tpc_1');
    expect(selectTarget(targets, 'example').url).toBe('https://example.com/page');
    expect(selectTarget(targets, 'missing')).toBeNull();
    expect(selectTarget([], null)).toBeNull();
  });
});
