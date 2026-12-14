import assert from 'node:assert/strict';
import crypto from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawn, spawnSync } from 'node:child_process';
import test from 'node:test';

const kit = path.resolve(import.meta.dirname, '..');
const loop = path.join(kit, 'bin', 'loop.mjs');
const fakeLh = path.join(kit, 'test', 'fake-lh.mjs');

/** A disposable repository with a configured contract, a real git worktree flow and the fake `lh`. */
function fixture(overrides = {}) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'loop-end-commands-'));
  const fakeRoot = path.join(root, 'fake-lh');
  fs.mkdirSync(fakeRoot);
  // A real executable shim: LOOP_LH is spawned directly, so args are never re-parsed by a shell.
  const fakeExecutable = path.join(fakeRoot, 'lh');
  fs.writeFileSync(fakeExecutable, `#!/bin/sh\nexec ${JSON.stringify(process.execPath)} ${JSON.stringify(fakeLh)} "$@"\n`, { mode: 0o755 });
  const envFor = (taskId, extra = {}) => ({
    ...process.env,
    LOOP_LH: fakeExecutable,
    FAKE_LH_ROOT: fakeRoot,
    ...(taskId ? { LOBEHUB_TASK_ID: taskId } : {}),
    ...extra,
  });
  const run = (args, options = {}) => spawnSync(process.execPath, [loop, ...args], { cwd: root, encoding: 'utf8', env: envFor(options.taskId, options.env) });
  const ok = (args, options) => {
    const result = run(args, options);
    assert.equal(result.status, 0, `loop ${args.join(' ')}\n${result.stdout}\n${result.stderr}`);
    return result.stdout.trim();
  };
  const raw = (command, args, options = {}) => spawnSync(command, args, { cwd: root, encoding: 'utf8', ...options });
  const git = (...args) => {
    const result = raw('git', args);
    assert.equal(result.status, 0, `git ${args.join(' ')}: ${result.stderr}`);
    return result.stdout.trim();
  };
  const write = (file, content) => {
    fs.mkdirSync(path.dirname(path.join(root, file)), { recursive: true });
    fs.writeFileSync(path.join(root, file), content);
  };
  const commit = (message, cwd = root) => { raw('git', ['add', '-A'], { cwd }); const r = raw('git', ['commit', '-qm', message], { cwd }); assert.equal(r.status, 0, r.stderr); };
  const json = (file) => JSON.parse(fs.readFileSync(path.join(root, file), 'utf8'));
  // Tolerates a server that has no tasks yet (nothing has been dispatched).
  const state = () => fs.existsSync(path.join(root, 'fake-lh/state.json')) ? json('fake-lh/state.json') : { tasks: {}, notified: [], calls: [] };
  const tasks = () => Object.values(state().tasks);
  const named = (name) => tasks().filter((task) => task.name === name);
  const feature = (id = 'F-001') => json('.loop/features.json').features.find((item) => item.id === id);
  // Task names are scoped to the repository (project + hash of the repo path),
  // so two repos sharing one LobeHub workspace cannot claim each other's tasks.
  const scope = () => {
    const project = String(json('.loop/config.json').project || 'fixture').replace(/[^\w.-]+/g, '-').slice(0, 40);
    return `${project}-${crypto.createHash('sha256').update(root).digest('hex').slice(0, 8)}`;
  };
  const implName = (n, id = 'F-001') => `${scope()} / ${id} · implement · a${n}`;
  const evalName = (n, id = 'F-001', round = 1) => `${scope()} / ${id} · evaluate · a${n}${round > 1 ? ` · r${round}` : ''}`;
  const attempt = (n = 1, id = 'F-001') => feature(id).attempts.find((item) => item.number === n);

  git('init', '-q', '-b', 'main');
  git('config', 'user.email', 'loop@example.com');
  git('config', 'user.name', 'Loop Test');
  write('README.md', '# fixture\n');
  write('src/.keep', '');
  commit('initial');
  ok(['init', '--project', 'fixture']);
  const config = json('.loop/config.json');
  Object.assign(config, { agents: { implementer: 'agt_impl', evaluator: 'agt_eval', planner: 'agt_plan' }, lobe: { enabled: true, originAgent: 'agt_plan', originTopic: 'tpc_plan' }, maxAttempts: 2 });
  write('.loop/config.json', `${JSON.stringify(config, null, 2)}\n`);
  ok(['feature', 'add', 'Scoped feature']);
  const contract = json('.loop/contracts/F-001.json');
  Object.assign(contract, { paths: ['src/**'], outOfScope: ['src/forbidden/**'] });
  contract.acceptance.commands = ['node -e "process.exit(0)"'];
  Object.assign(contract, overrides);
  write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  commit('loop contract');
  return { root, run, ok, raw, git, write, commit, json, state, tasks, named, feature, attempt, envFor, implName, evalName };
}

/** Commit a file into an attempt worktree and return the new HEAD. */
function candidate(f, worktree, file, content, message = 'implement') {
  const absolute = path.join(worktree, file);
  fs.mkdirSync(path.dirname(absolute), { recursive: true });
  fs.writeFileSync(absolute, content);
  f.git('-C', worktree, 'add', '-A');
  f.git('-C', worktree, 'commit', '-qm', message);
  return f.git('-C', worktree, 'rev-parse', 'HEAD');
}
/** LobeHub finalizes a deferred completion when the run ends. */
const settleTask = (f, taskId) => {
  const state = f.state();
  const task = state.tasks[taskId];
  if (task.completionRequested && task.status !== 'completed') {
    task.status = 'completed';
    if (task.origin) state.notified.push({ agentId: task.origin.agentId, topicId: task.origin.topicId, via: 'task-origin', task: task.id });
  }
  fs.writeFileSync(path.join(f.root, 'fake-lh', 'state.json'), `${JSON.stringify(state, null, 2)}\n`);
};
const dispatch = (f) => f.ok(['task', 'create', 'F-001', '--run']);
const submit = (f, n, head, env = {}) => f.run(['submit', '--feature', 'F-001', '--base', f.attempt(n).base, '--head', head], { taskId: f.attempt(n).implementTaskId, env });
const verdict = (f, n, result, extraEnv = {}, args = []) => {
  const attempt = f.attempt(n);
  return f.run(['verdict', '--feature', 'F-001', '--sha', attempt.head, '--result', result, '--summary', `${result} verdict`, ...args], { taskId: attempt.evaluatorTaskId, env: extraEnv });
};
const cleanup = (t, f) => t.after(() => fs.rmSync(f.root, { recursive: true, force: true }));
/** This process's start time, so a hand-written lock entry looks live. */
const ownStart = () => {
  const stat = fs.readFileSync(`/proc/${process.pid}/stat`, 'utf8');
  return stat.slice(stat.lastIndexOf(')') + 2).split(' ')[19];
};
/** Hold the ledger lock from the test process, as another command would. */
function holdLock(f) {
  // The lock is one file, published atomically; holding it means writing a record
  // owned by this (live) process. No ordering, so no mtime games.
  const dir = path.join(f.root, '.loop', 'locks');
  fs.mkdirSync(dir, { recursive: true });
  const file = path.join(dir, 'ledger.lock');
  fs.writeFileSync(file, JSON.stringify({ pid: process.pid, startedAt: ownStart(), token: 'held-by-test', heldFor: 'F-001', acquiredAt: new Date().toISOString() }));
  return () => fs.rmSync(file, { force: true });
}
/** Assert a command succeeded, with its output on failure. */
const ok0 = (result) => assert.equal(result.status, 0, `loop exited ${result.status}\n${result.stdout}\n${result.stderr}`);

// ── happy path ────────────────────────────────────────────────────────────────

test('submit records the candidate and verdict lands the exact SHA once', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'hello\n');
  ok0(submit(f, 1, head));
  const manifest = f.json('.loop/candidates/F-001-a1.json');
  assert.equal(manifest.head, head);
  assert.deepEqual(manifest.changedFiles, ['src/hello.txt']);
  // The evaluator is dispatched before the implementer is completed, and the ledger says so first.
  assert.equal(f.attempt(1).state, 'verifying');
  assert.equal(f.named(f.evalName(1))[0].instruction.includes(head), true);
  assert.equal(f.named(f.evalName(1))[0].topics.length, 1, 'evaluator has an agent run');
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.git('rev-parse', 'HEAD'), head);
  assert.equal(f.feature().passes, true);
  assert.equal(f.attempt(1).state, 'landed');
  assert.equal(f.attempt(1).mergeSha, head);
  // A pass is a terminal outcome and wakes the planner exactly once.
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 1);
});

test('a failing acceptance starts one fresh attempt that lands on retry', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = ['node -e "process.exit(require(\'fs\').readFileSync(\'src/hello.txt\',\'utf8\').trim() === \'fixed\' ? 0 : 1)"'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('acceptance requires fixed');
  dispatch(f);
  const first = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'broken\n');
  ok0(submit(f, 1, first));
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.feature().passes, false);
  assert.equal(f.attempt(2).state, 'implementing');
  assert.equal(f.feature().currentAttempt, 2);
  assert.match(f.named(f.implName(2))[0].instruction, /Repair brief[\s\S]*pass verdict/);
  // A routine retry is quiet: the planner is not woken between attempts.
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 0);
  const second = candidate(f, f.attempt(2).worktree, 'src/hello.txt', 'fixed\n');
  ok0(submit(f, 2, second));
  ok0(verdict(f, 2, 'pass'));
  assert.equal(f.feature().passes, true);
  assert.equal(f.git('rev-parse', 'HEAD'), second);
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 1);
});

test('a second failed attempt exhausts without a third implementer', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = ['node -e "process.exit(1)"'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('always failing acceptance');
  dispatch(f);
  ok0(submit(f, 1, candidate(f, f.attempt(1).worktree, 'src/a.txt', 'a\n')));
  ok0(verdict(f, 1, 'pass'));
  ok0(submit(f, 2, candidate(f, f.attempt(2).worktree, 'src/b.txt', 'b\n')));
  const exhausted = verdict(f, 2, 'pass');
  ok0(exhausted);
  assert.match(exhausted.stdout, /Attempt budget exhausted/);
  assert.equal(f.feature().state, 'exhausted');
  assert.equal(f.feature().attempts.length, 2);
  assert.equal(f.named(f.implName(3)).length, 0);
});

// ── finding 1: lost create response must not duplicate a task ─────────────────

test('a lost task-create response does not duplicate the evaluator', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'hello\n');
  const crashed = submit(f, 1, head, { FAKE_LH_FAIL_AFTER_CREATE: '1' });
  assert.equal(crashed.status, 4);
  assert.equal(f.named(f.evalName(1)).length, 1, 'the server created one evaluator');
  ok0(submit(f, 1, head));
  assert.equal(f.named(f.evalName(1)).length, 1, 'the rerun reuses it');
  assert.equal(f.attempt(1).evaluatorTaskId, f.named(f.evalName(1))[0].id);
  assert.equal(f.attempt(1).state, 'verifying');
});

test('a lost task-create response does not duplicate the retry implementer', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = ['node -e "process.exit(1)"'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('always failing acceptance');
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  const crashed = verdict(f, 1, 'pass', { FAKE_LH_FAIL_AFTER_CREATE: '1' });
  assert.equal(crashed.status, 4);
  assert.equal(f.named(f.implName(2)).length, 1, 'the server created exactly one a2 task');
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.named(f.implName(2)).length, 1, 'the rerun reuses the created attempt');
  assert.equal(f.feature().attempts.filter((item) => item.number === 2).length, 1, 'one ledger record for a2');
  assert.equal(f.feature().currentAttempt, 2);
  // The point of the retry is that the next implementer actually runs. A task that
  // exists but was never dispatched would leave the feature waiting forever.
  const a2 = f.attempt(2);
  assert.ok(a2.implementTaskId, 'the ledger holds the a2 task id');
  const task = f.state().tasks[a2.implementTaskId];
  assert.equal(task.status, 'running', 'the a2 implementer is running');
  assert.equal(task.topics.length, 1, 'and has a real agent run');
});

// ── finding 2: lost complete response must not wedge the chain ────────────────

test('a lost complete response after submit is repaired by a rerun', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'hello\n');
  const crashed = submit(f, 1, head, { FAKE_LH_FAIL_AFTER_COMPLETE: '1' });
  assert.equal(crashed.status, 4);
  // The server registered the completion request; the run ends and the task completes.
  const implementer = f.attempt(1).implementTaskId;
  settleTask(f, implementer);
  assert.equal(f.state().tasks[implementer].status, 'completed');
  ok0(submit(f, 1, head));
  assert.equal(f.named(f.evalName(1)).length, 1);
  assert.equal(f.attempt(1).state, 'verifying');
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.feature().passes, true);
});

test('a lost complete response after a retry verdict is repaired by a rerun', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = ['node -e "process.exit(1)"'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('always failing acceptance');
  dispatch(f);
  ok0(submit(f, 1, candidate(f, f.attempt(1).worktree, 'src/a.txt', 'a\n')));
  const evaluator = f.attempt(1).evaluatorTaskId;
  const crashed = verdict(f, 1, 'pass', { FAKE_LH_FAIL_AFTER_COMPLETE: '1' });
  assert.equal(crashed.status, 4);
  settleTask(f, evaluator);
  assert.equal(f.state().tasks[evaluator].status, 'completed');
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.feature().currentAttempt, 2);
  assert.equal(f.feature().attempts.length, 2);
  // a2's implementer can submit even though a1's evaluator is already completed.
  const second = candidate(f, f.attempt(2).worktree, 'src/b.txt', 'b\n');
  ok0(submit(f, 2, second));
  assert.equal(f.attempt(2).state, 'verifying');
});

// ── finding 3: initial task create must be resumable ──────────────────────────

test('task create resumes after a lost create response', (t) => {
  const f = fixture();
  cleanup(t, f);
  const crashed = f.run(['task', 'create', 'F-001', '--run'], { env: { FAKE_LH_FAIL_AFTER_CREATE: '1' } });
  assert.equal(crashed.status, 4);
  assert.equal(f.named(f.implName(1)).length, 1);
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  assert.equal(f.named(f.implName(1)).length, 1);
  assert.equal(f.feature().currentAttempt, 1);
  assert.equal(f.attempt(1).implementTaskId, f.named(f.implName(1))[0].id);
  assert.equal(f.named(f.implName(1))[0].topics.length, 1, 'the implementer has an agent run');
  assert.equal(f.feature().attempts.length, 1, 'one ledger record for a1');
});

test('task create resumes after a run-trigger failure left the task running', (t) => {
  const f = fixture();
  cleanup(t, f);
  const crashed = f.run(['task', 'create', 'F-001', '--run'], { env: { FAKE_LH_FAIL_AFTER_START: '1' } });
  assert.equal(crashed.status, 4);
  const task = f.named(f.implName(1))[0];
  assert.equal(task.status, 'running', 'the real CLI leaves the task running with no agent run');
  assert.equal(task.topics.length, 0);
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  assert.equal(f.named(f.implName(1)).length, 1);
  assert.equal(f.named(f.implName(1))[0].topics.length, 1, 'the rerun actually triggers the run');
});

// ── finding 4: `running` is not proof of dispatch ─────────────────────────────

test('a next task left running without a run is dispatched by the rerun', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'hello\n');
  const crashed = submit(f, 1, head, { FAKE_LH_FAIL_AFTER_START: '1' });
  assert.equal(crashed.status, 4);
  const evaluator = f.named(f.evalName(1))[0];
  assert.equal(evaluator.status, 'running');
  assert.equal(evaluator.topics.length, 0);
  ok0(submit(f, 1, head));
  assert.equal(f.named(f.evalName(1))[0].topics.length, 1, 'the rerun triggered the agent run');
  assert.equal(f.named(f.evalName(1))[0].status, 'running');
});

// ── finding 5: the ledger is ready before the next task can run ───────────────

test('the ledger records verifying before the evaluator is dispatched', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'hello\n');
  // Lose the response right after the evaluator is dispatched: the ledger must already be correct.
  const crashed = submit(f, 1, head, { FAKE_LH_FAIL_AFTER_COMMENT: '1' });
  assert.equal(crashed.status, 4);
  assert.equal(f.attempt(1).state, 'verifying');
  assert.equal(f.attempt(1).evaluatorTaskId, f.named(f.evalName(1))[0].id);
  // The evaluator can therefore record a verdict while the implementer is still open.
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.feature().passes, true);
});

test('the ledger records attempt 2 before its implementer is dispatched', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = ['node -e "process.exit(1)"'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('always failing acceptance');
  dispatch(f);
  ok0(submit(f, 1, candidate(f, f.attempt(1).worktree, 'src/a.txt', 'a\n')));
  const crashed = verdict(f, 1, 'pass', { FAKE_LH_FAIL_AFTER_COMMENT: '1' });
  assert.equal(crashed.status, 4);
  assert.equal(f.feature().currentAttempt, 2);
  assert.equal(f.attempt(2).state, 'implementing');
  const second = candidate(f, f.attempt(2).worktree, 'src/b.txt', 'b\n');
  ok0(submit(f, 2, second));
  assert.equal(f.attempt(2).state, 'verifying');
});

// ── finding 6: landing is idempotent ──────────────────────────────────────────

test('a crash after the merge but before the ledger write is a landed pass on rerun', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'hello\n');
  ok0(submit(f, 1, head));
  // Simulate the crash window: the merge happened, the ledger did not record it.
  f.git('merge', '--ff-only', head);
  assert.equal(f.git('rev-parse', 'HEAD'), head);
  assert.equal(f.feature().passes, false);
  assert.equal(f.attempt(1).state, 'verifying');
  // The acceptance receipt from the interrupted verdict exists.
  fs.mkdirSync(path.join(f.root, '.loop/evaluations'), { recursive: true });
  fs.writeFileSync(path.join(f.root, '.loop/evaluations', `F-001-a1-${head.slice(0, 12)}.json`), JSON.stringify({ result: 'pass' }));
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.feature().passes, true);
  assert.equal(f.attempt(1).state, 'landed');
  assert.equal(f.feature().state, 'done');
  assert.equal(f.git('rev-parse', 'HEAD'), head);
});

test('landing refuses a candidate when the base has genuinely moved', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'hello\n');
  ok0(submit(f, 1, head));
  f.write('unrelated.txt', 'landed elsewhere\n');
  f.commit('unrelated change on main');
  const moved = f.git('rev-parse', 'HEAD');
  ok0(verdict(f, 1, 'pass'));
  assert.notEqual(f.git('rev-parse', 'HEAD'), head);
  assert.equal(f.git('rev-parse', 'HEAD'), moved);
  assert.equal(f.feature().passes, false);
  assert.equal(f.attempt(1).state, 'error');
  assert.equal(f.state().notified.filter((n) => /ERROR/.test(n.content || '')).length, 1);
});

// ── finding 7: infrastructure errors are not implementation failures ──────────

test('a verifier infrastructure error re-verifies the same candidate, not a new attempt', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  const head = f.attempt(1).head;
  const result = verdict(f, 1, 'pass', brokenVerifier(f));
  ok0(result);
  assert.match(result.stdout, /ERROR/);
  assert.match(result.stdout, /Re-verifying the same candidate/);
  // Same attempt, same SHA, a fresh evaluator — and no second implementer.
  assert.equal(f.feature().attempts.length, 1, 'no new attempt was provisioned');
  assert.equal(f.named(f.implName(2)).length, 0, 'no implementer was dispatched');
  assert.equal(f.attempt(1).state, 'verifying');
  assert.equal(f.attempt(1).verificationRound, 2);
  assert.equal(f.attempt(1).head, head, 'the candidate did not change');
  const round2 = f.attempt(1).verifications.find((item) => item.round === 2);
  assert.ok(round2, 'round 2 is recorded');
  const task = f.state().tasks[round2.taskId];
  assert.equal(task.status, 'running', 'the round-2 evaluator is running');
  assert.equal(task.topics.length, 1, 'and has a real agent run');
  assert.ok(task.instruction.includes(head), 'round 2 evaluates the same SHA');
  assert.match(task.instruction, /Verification round: 2 of 2/);
  assert.equal(f.named(f.evalName(1, 'F-001', 2)).length, 1, 'the round-2 task name includes r2');
  // Routine re-verification is silent, like a routine retry.
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 0);
});

// ── finding 8: routine retries do not wake the planner ────────────────────────

test('only terminal outcomes notify the planner, and each only once', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = ['node -e "process.exit(1)"'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('always failing acceptance');
  dispatch(f);
  ok0(submit(f, 1, candidate(f, f.attempt(1).worktree, 'src/a.txt', 'a\n')));
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.state().notified.length, 0, 'the routine retry is silent');
  // No task carries the planner origin, so no task-completion callback can wake it either.
  assert.equal(f.tasks().some((task) => task.origin), false);
  ok0(submit(f, 2, candidate(f, f.attempt(2).worktree, 'src/b.txt', 'b\n')));
  const exhausted = verdict(f, 2, 'pass');
  ok0(exhausted);
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 1);
  // Rerunning a recorded outcome does not notify again.
  ok0(verdict(f, 2, 'pass'));
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 1);
});

// ── finding 9 & 10: contract enforcement ──────────────────────────────────────

test('test policy: new tests, deletions and skip variants are enforced', (t) => {
  const f = fixture();
  cleanup(t, f);
  f.write('tests/existing.test.js', 'test("works", () => {});\n');
  const contract = f.json('.loop/contracts/F-001.json');
  Object.assign(contract, { paths: ['src/**', 'tests/**'], testPolicy: { newTests: 'forbidden', skipOrOnly: 'forbidden', allowedModifications: ['tests/existing.test.js'] } });
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('existing test');
  dispatch(f);
  const worktree = f.attempt(1).worktree;
  const added = candidate(f, worktree, 'tests/new.test.js', 'test("new", () => {});\n');
  let result = submit(f, 1, added);
  assert.equal(result.status, 2);
  assert.match(result.stderr, /added test/);
  f.git('-C', worktree, 'reset', '-q', '--hard', f.attempt(1).base);
  const skipped = candidate(f, worktree, 'tests/existing.test.js', 'xit("works", () => {});\n');
  result = submit(f, 1, skipped);
  assert.equal(result.status, 2);
  assert.match(result.stderr, /skip\/only/);
  f.git('-C', worktree, 'reset', '-q', '--hard', f.attempt(1).base);
  const todo = candidate(f, worktree, 'tests/existing.test.js', 'test.todo("works");\n');
  result = submit(f, 1, todo);
  assert.equal(result.status, 2);
  f.git('-C', worktree, 'reset', '-q', '--hard', f.attempt(1).base);
  f.raw('git', ['-C', worktree, 'rm', '-q', 'tests/existing.test.js']);
  f.git('-C', worktree, 'commit', '-qm', 'delete test');
  const deleted = f.git('-C', worktree, 'rev-parse', 'HEAD');
  result = submit(f, 1, deleted);
  assert.equal(result.status, 2);
  assert.match(result.stderr, /deleted test/);
});

test('no part of .loop can ride in a candidate, even with a broad scope', (t) => {
  const f = fixture({ paths: ['**'] });
  cleanup(t, f);
  dispatch(f);
  const worktree = f.attempt(1).worktree;
  const config = candidate(f, worktree, '.loop/config.json', '{}\n');
  let result = submit(f, 1, config);
  assert.equal(result.status, 2);
  assert.match(result.stderr, /loop control state/);
  f.git('-C', worktree, 'reset', '-q', '--hard', f.attempt(1).base);
  f.raw('git', ['-C', worktree, 'rm', '-q', '-r', '--cached', '.loop']);
  f.git('-C', worktree, 'commit', '-qm', 'drop loop state');
  const contract = candidate(f, worktree, '.loop/contracts/F-001.json', '{"paths":["**"]}\n');
  result = submit(f, 1, contract);
  assert.equal(result.status, 2);
  assert.match(result.stderr, /loop control state/);
});

// ── finding 11: top-level guard against the real view shape ───────────────────

test('end commands refuse a subtask, using the real `parent` field', (t) => {
  const f = fixture();
  cleanup(t, f);
  f.run(['task', 'create', 'F-001', '--run']);
  const implementer = f.named(f.implName(1))[0];
  // Mutate and persist in one step: `state()` re-reads from disk, so a fresh call would drop this.
  const server = f.state();
  server.tasks[implementer.id].parent = { id: 'task_parent', identifier: 'T-0' };
  fs.writeFileSync(path.join(f.root, 'fake-lh', 'state.json'), JSON.stringify(server));
  const head = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'hello\n');
  const result = submit(f, 1, head);
  assert.equal(result.status, 4);
  assert.match(result.stderr, /subtask/);
  assert.equal(f.named(f.evalName(1)).length, 0);
});

// ── finding 12 & 13: blocked features and contract-defect recovery ────────────

test('a blocked feature cannot be dispatched, submitted or landed until unblocked', (t) => {
  const f = fixture();
  cleanup(t, f);
  f.ok(['feature', 'block', 'F-001', '--reason', 'not ready']);
  const blocked = f.run(['task', 'create', 'F-001', '--run']);
  assert.equal(blocked.status, 4);
  assert.match(blocked.stderr, /blocked/);
  assert.equal(f.named(f.implName(1)).length, 0);
  f.ok(['feature', 'unblock', 'F-001']);
  dispatch(f);
  const head = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'hello\n');
  ok0(submit(f, 1, head));
  f.ok(['feature', 'block', 'F-001', '--reason', 'hold landing']);
  const held = verdict(f, 1, 'pass');
  assert.equal(held.status, 4);
  assert.equal(f.git('rev-parse', 'HEAD') === head, false);
  f.ok(['feature', 'unblock', 'F-001']);
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.feature().passes, true);
});

test('contract_defect lets the planner revise the contract and start a fresh attempt', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'hello\n');
  ok0(submit(f, 1, head));
  ok0(verdict(f, 1, 'contract_defect'));
  assert.equal(f.feature().state, 'contract_defect');
  assert.equal(f.feature().attempts.length, 1, 'a contract defect consumes no attempt');
  // Revise the contract.
  const contract = f.json('.loop/contracts/F-001.json');
  contract.description = 'clarified';
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('revise contract');
  f.ok(['contract', 'accept', 'F-001']);
  dispatch(f);
  assert.equal(f.feature().attempts.length, 2);
  assert.equal(f.feature().currentAttempt, 2);
  assert.equal(f.named(f.implName(2)).length, 1);
});

// ── wrong identity / scope ────────────────────────────────────────────────────

test('verdict rejects the wrong SHA and leaves the evaluator open', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'hello\n');
  ok0(submit(f, 1, head));
  const attempt = f.attempt(1);
  const result = f.run(['verdict', '--feature', 'F-001', '--sha', attempt.base, '--result', 'pass', '--summary', 'wrong'], { taskId: attempt.evaluatorTaskId });
  assert.equal(result.status, 2);
  assert.match(result.stderr, /not dispatched candidate/);
  assert.equal(f.feature().passes, false);
});

test('submit rejects out-of-scope changes without dispatching an evaluator', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = candidate(f, f.attempt(1).worktree, 'outside.txt', 'nope\n');
  const result = submit(f, 1, head);
  assert.equal(result.status, 2);
  assert.match(result.stderr, /outside contract paths/);
  assert.equal(f.named(f.evalName(1)).length, 0);
});

test('a changed contract is rejected after dispatch', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.paths = ['src/**', 'elsewhere/**'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('silently widen the contract');
  const head = candidate(f, f.attempt(1).worktree, 'src/hello.txt', 'hello\n');
  const result = submit(f, 1, head);
  assert.equal(result.status, 2);
  assert.match(result.stderr, /contract hash changed/);
});

// ── second review: the state machine must only move forward ──────────────────

const failingAcceptance = (f) => {
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = ['node -e "process.exit(1)"'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('always failing acceptance');
};
const submitHead = (f, n, env = {}) => submit(f, n, f.attempt(n).head, env);
/** A PATH whose `git` fails only on `worktree`, so the verifier cannot run. */
const brokenVerifier = (f) => {
  const realGit = f.raw('sh', ['-c', 'command -v git']).stdout.trim();
  assert.ok(realGit && !realGit.includes('git-wrapper'), `resolved real git: ${realGit}`);
  const bin = path.join(f.root, 'git-wrapper');
  fs.mkdirSync(bin, { recursive: true });
  fs.writeFileSync(path.join(bin, 'git'), `#!/bin/sh\nfor a in "$@"; do if [ "$a" = "worktree" ]; then echo "simulated worktree failure" >&2; exit 1; fi; done\nexec ${JSON.stringify(realGit)} "$@"\n`, { mode: 0o755 });
  return { PATH: `${bin}:${process.env.PATH}` };
};
/** Run a verdict as a specific verification round's evaluator task. */
const verdictAs = (f, n, round, result, env = {}) => {
  const task = f.attempt(n).verifications.find((item) => item.round === round).taskId;
  return f.run(['verdict', '--feature', 'F-001', '--sha', f.attempt(n).head, '--result', result, '--summary', `round ${round} verdict`], { taskId: task, env });
};
/** Put a real change in attempt n's worktree so there is something to submit. */
const change = (f, n, tag = 'x') => candidate(f, f.attempt(n).worktree, `src/${tag}.txt`, `${tag}\n`);

test('task create never resurrects a failed attempt after exhaustion', (t) => {
  const f = fixture();
  cleanup(t, f);
  failingAcceptance(f);
  dispatch(f);
  const head1 = change(f, 1, 'x');
  ok0(submit(f, 1, head1));
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.feature().currentAttempt, 2);
  const head2 = change(f, 2, 'y');
  ok0(submit(f, 2, head2));
  ok0(verdict(f, 2, 'pass'));
  assert.equal(f.feature().state, 'exhausted');
  const before = JSON.stringify(f.feature().attempts.map((a) => [a.number, a.state]));
  const rerun = f.run(['task', 'create', 'F-001', '--run']);
  assert.equal(rerun.status, 4, 'an exhausted feature cannot be re-dispatched');
  assert.equal(JSON.stringify(f.feature().attempts.map((a) => [a.number, a.state])), before);
  assert.equal(f.feature().currentAttempt, 2);
  assert.equal(f.feature().state, 'exhausted');
  // The failed attempt 1 cannot be submitted or re-dispatched either.
  const dead = submitHead(f, 1);
  assert.equal(dead.status, 4);
});

test('task create during a live retry resumes attempt 2 and never rewinds to 1', (t) => {
  const f = fixture();
  cleanup(t, f);
  failingAcceptance(f);
  dispatch(f);
  const head1 = change(f, 1, 'x');
  ok0(submit(f, 1, head1));
  ok0(verdict(f, 1, 'pass'));
  const impl2 = f.attempt(2).implementTaskId;
  assert.equal(f.feature().currentAttempt, 2);
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  assert.equal(f.feature().currentAttempt, 2, 'the pointer was not rewound');
  assert.equal(f.attempt(1).state, 'retrying', 'the failed attempt stays finished');
  assert.equal(f.attempt(2).state, 'implementing');
  assert.equal(f.attempt(2).implementTaskId, impl2, 'attempt 2 kept its own task');
  assert.equal(f.named(f.implName(1)).length, 1, 'attempt 1 was not re-dispatched');
});

test('task create while an evaluator is live leaves the ledger untouched', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head1 = change(f, 1, 'x');
  ok0(submit(f, 1, head1));
  assert.equal(f.attempt(1).state, 'verifying');
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  assert.equal(f.attempt(1).state, 'verifying', 'verifying was not overwritten');
  assert.equal(f.feature().state, 'verifying');
  assert.equal(f.named(f.evalName(1)).length, 1, 'no second evaluator was created');
});

test('a stale verdict for an older attempt cannot corrupt a live attempt', (t) => {
  const f = fixture();
  cleanup(t, f);
  failingAcceptance(f);
  dispatch(f);
  const head1 = change(f, 1, 'x');
  ok0(submit(f, 1, head1));
  ok0(verdict(f, 1, 'pass'));
  const head2 = change(f, 2, 'y');
  ok0(submit(f, 2, head2));
  assert.equal(f.attempt(2).state, 'verifying');
  // The operator reruns attempt 1's verdict while attempt 2 is being evaluated.
  const stale = verdict(f, 1, 'pass');
  ok0(stale);
  assert.match(stale.stdout, /outcome already recorded/);
  assert.equal(f.attempt(2).state, 'verifying', 'attempt 2 was not rewound');
  assert.equal(f.feature().state, 'verifying');
  assert.equal(f.feature().currentAttempt, 2);
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 0, 'a stale replay notifies nobody');
});

test('a failed planner notification is retried by the rerun', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head1 = change(f, 1, 'x');
  ok0(submit(f, 1, head1));
  // `lh notify` fails once: the rerun must send it, not skip it as already done.
  const flaky = path.join(f.root, 'lh-flaky');
  fs.writeFileSync(flaky, `#!/bin/sh\ncase "$1" in notify) if [ ! -f "${f.root}/notify-failed" ]; then touch "${f.root}/notify-failed"; echo "simulated notify failure" >&2; exit 1; fi;; esac\nexec ${JSON.stringify(f.json('.loop/config.json') && path.join(f.root, 'fake-lh', 'lh'))} "$@"\n`, { mode: 0o755 });
  const first = f.run(['verdict', '--feature', 'F-001', '--sha', f.attempt(1).head, '--result', 'pass', '--summary', 'ok'], { taskId: f.attempt(1).evaluatorTaskId, env: { LOOP_LH: flaky } });
  assert.equal(first.status, 4, 'the failed send is reported, not hidden');
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 0);
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 1, 'the rerun delivered the notification');
  assert.equal(f.feature().passes, true);
});

test('contract revisions never spend the implementation budget', (t) => {
  const f = fixture();
  cleanup(t, f);
  const revise = () => {
    const contract = f.json('.loop/contracts/F-001.json');
    contract.description = `revised ${Math.random()}`;
    f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
    f.commit('revise contract');
    f.ok(['contract', 'accept', 'F-001']);
  };
  for (const n of [1, 2]) {
    ok0(f.run(['task', 'create', 'F-001', '--run']));
    const headN = change(f, n, `rev${n}`);
    ok0(submit(f, n, headN));
    ok0(verdict(f, n, 'contract_defect'));
    revise();
  }
  // Two defects consumed no implementation attempt, so a third attempt is allowed.
  const third = f.run(['task', 'create', 'F-001', '--run']);
  ok0(third);
  assert.equal(f.feature().attempts.length, 3);
  assert.equal(f.feature().currentAttempt, 3);
  assert.deepEqual(f.feature().attempts.map((a) => a.state).slice(0, 2), ['superseded', 'superseded']);
});

test('task create refuses a contract defect that was not accepted', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head1 = change(f, 1, 'x');
  ok0(submit(f, 1, head1));
  ok0(verdict(f, 1, 'contract_defect'));
  const stale = f.run(['task', 'create', 'F-001', '--run']);
  assert.equal(stale.status, 4, 'a new attempt must not start on the rejected contract');
  assert.match(stale.stderr, /unresolved contract defect/);
  assert.equal(f.feature().attempts.length, 1);
});

test('a verifier error re-verifies, then stops at the cap and tells the planner', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  const broken = brokenVerifier(f);
  ok0(verdict(f, 1, 'pass', broken));
  assert.equal(f.attempt(1).verificationRound, 2);
  // Round 2 hits the same broken environment: the cap is 2, so this is terminal.
  const second = f.run(['verdict', '--feature', 'F-001', '--sha', f.attempt(1).head, '--result', 'pass', '--summary', 'again'], { taskId: f.attempt(1).evaluatorTaskId, env: broken });
  ok0(second);
  assert.match(second.stdout, /No verification rounds left/);
  assert.equal(f.attempt(1).state, 'error');
  assert.equal(f.feature().attempts.length, 1, 'one implementer for the whole exchange');
  assert.equal(f.named(f.implName(2)).length, 0);
  // The planner is told once, at the cap — not for the routine re-verification.
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 1);
  // And the feature is not dead: the second implementation attempt is still there.
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  assert.equal(f.feature().currentAttempt, 2);
});

test('a resume of submit rejects a different candidate instead of reporting success', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head1 = change(f, 1, 'x');
  ok0(submit(f, 1, head1));
  const accepted = f.attempt(1).head;
  const other = candidate(f, f.attempt(1).worktree, 'src/other.txt', 'other\n');
  const stale = submit(f, 1, other);
  assert.equal(stale.status, 2);
  assert.match(stale.stderr, /cannot be resubmitted/);
  assert.equal(f.attempt(1).head, accepted, 'the evaluator still has the accepted candidate');
  assert.equal(f.named(f.evalName(1)).length, 1);
  // Resubmitting the accepted candidate is an idempotent resume.
  ok0(submit(f, 1, accepted));
  assert.equal(f.named(f.evalName(1)).length, 1);
});

test('two repositories sharing one workspace never claim each other\'s tasks', (t) => {
  const a = fixture();
  cleanup(t, a);
  // A second, separate repository with the same feature id. It points at repo A's
  // LobeHub workspace from the start, so the two genuinely share one task list.
  const b = fixture();
  t.after(() => fs.rmSync(b.root, { recursive: true, force: true }));
  const shared = path.join(a.root, 'fake-lh');
  const runB = (args) => b.run(args, { env: { FAKE_LH_ROOT: shared } });

  ok0(a.run(['task', 'create', 'F-001', '--run']));
  const aTask = a.named(a.implName(1))[0];
  assert.ok(aTask, 'repo A created its implementer');

  ok0(runB(['task', 'create', 'F-001', '--run']));
  const server = JSON.parse(fs.readFileSync(path.join(shared, 'state.json'), 'utf8'));
  const implementers = Object.values(server.tasks).filter((task) => /F-001 · implement · a1/.test(task.name));
  assert.equal(implementers.length, 2, 'each repository has its own task');
  assert.notEqual(b.attempt(1).implementTaskId, aTask.id, 'repo B did not adopt repo A\'s task');
  // Each task carries its own repository's instruction, not the other's.
  const bTask = server.tasks[b.attempt(1).implementTaskId];
  assert.ok(bTask.instruction.includes(b.root), 'repo B\'s task names repo B\'s worktree');
  assert.ok(aTask.instruction.includes(a.root), 'repo A\'s task names repo A\'s worktree');
  assert.match(aTask.name, /^fixture-[0-9a-f]{8} \/ F-001/);
});

// ── legacy commands on the attempt-keyed layout ───────────────────────────────

test('task comment resolves a feature, an attempt, a role or a raw task id', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = change(f, 1, 'x');
  ok0(submit(f, 1, head));
  const { implementTaskId, evaluatorTaskId } = f.attempt(1);
  ok0(f.run(['task', 'comment', 'F-001', '-m', 'via feature id']));
  ok0(f.run(['task', 'comment', 'F-001-a1', '-m', 'via attempt key']));
  ok0(f.run(['task', 'comment', 'F-001-a1:evaluate', '-m', 'via role']));
  ok0(f.run(['task', 'comment', 'F-001-a1:implement', '-m', 'via implement role']));
  ok0(f.run(['task', 'comment', implementTaskId, '-m', 'via task id']));
  // A feature has one live task at a time: here that is the evaluator.
  assert.deepEqual(f.state().tasks[evaluatorTaskId].comments.slice(-3), ['via feature id', 'via attempt key', 'via role']);
  assert.deepEqual(f.state().tasks[implementTaskId].comments.slice(-2), ['via implement role', 'via task id']);
});

test('legacy land refuses a blocked feature and leaves the base branch alone', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = change(f, 1, 'x');
  ok0(submit(f, 1, head));
  const before = f.git('rev-parse', 'HEAD');
  f.ok(['feature', 'block', 'F-001', '--reason', 'hold']);
  const refused = f.run(['land', 'F-001', '--sha', head]);
  assert.equal(refused.status, 1);
  assert.match(refused.stderr, /blocked/);
  assert.equal(f.git('rev-parse', 'HEAD'), before, 'nothing was merged');
  assert.equal(f.feature().passes, false);
});

test('unblock restores the live state instead of a dead open', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  assert.equal(f.feature().state, 'verifying');
  f.ok(['feature', 'block', 'F-001', '--reason', 'hold']);
  assert.equal(f.feature().state, 'blocked');
  f.ok(['feature', 'unblock', 'F-001']);
  assert.equal(f.feature().state, 'verifying', 'the in-flight evaluator is not lost');
  assert.equal(f.attempt(1).state, 'verifying');
  // And the chain still finishes normally afterwards.
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.feature().passes, true);
});

test('a short -m flag is parsed as a value, not a positional', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  // `task comment <id> -m "..."` is the documented form; it must not print usage.
  const result = f.run(['task', 'comment', f.attempt(1).implementTaskId, '-m', 'short flag works']);
  ok0(result);
  assert.equal(f.state().tasks[f.attempt(1).implementTaskId].comments.at(-1), 'short flag works');
});

// ── an acceptance command that cannot run is an environment error ────────────

test('a missing acceptance binary is an error that re-verifies, not a failed attempt', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = ['definitely-not-a-real-binary --flag'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('acceptance binary is missing');
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const first = verdict(f, 1, 'pass');
  ok0(first);
  assert.match(first.stdout, /ERROR/);
  assert.match(first.stdout, /command not found/);
  assert.match(first.stdout, /Re-verifying the same candidate/);
  assert.equal(f.attempt(1).verificationRound, 2);
  assert.equal(f.feature().attempts.length, 1, 'the environment broke, not the implementation');
  // The environment is still broken, so round 2 stops at the cap.
  const second = f.run(['verdict', '--feature', 'F-001', '--sha', f.attempt(1).head, '--result', 'pass', '--summary', 'again'], { taskId: f.attempt(1).evaluatorTaskId });
  ok0(second);
  assert.equal(f.attempt(1).state, 'error');
  assert.equal(f.feature().passes, false);
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 1);
});

// ── third review: the verifier must fail closed and the budget must be exact ──

test('a failing acceptance command in a pipeline is a FAIL, never a PASS', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  // `/bin/sh` returns the last pipeline stage's status, so this exits 0 unless
  // acceptance runs under pipefail.
  contract.acceptance.commands = ['node -e "process.exit(1)" | cat'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('acceptance uses a pipeline');
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const result = verdict(f, 1, 'pass');
  ok0(result);
  assert.match(result.stdout, /FAIL/, 'the pipeline failure is not hidden');
  assert.equal(f.feature().passes, false, 'a failing candidate is not landed');
  assert.equal(f.git('rev-parse', 'HEAD') !== f.attempt(1).head, true, 'the base branch did not move');
});

test('a missing binary in a pipeline is an error, never a PASS', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = ['definitely-not-a-real-binary | cat'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('acceptance binary is missing');
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const result = verdict(f, 1, 'pass');
  ok0(result);
  assert.match(result.stdout, /ERROR/);
  assert.equal(f.feature().passes, false, 'nothing landed');
  assert.equal(f.feature().attempts.length, 1, 'no attempt was spent');
});

test('a contract defect does not spend an implementation attempt', (t) => {
  const f = fixture();
  cleanup(t, f);
  failingAcceptance(f);
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  const h1 = change(f, 1, 'a');
  ok0(submit(f, 1, h1));
  ok0(verdict(f, 1, 'contract_defect'));
  const contract = f.json('.loop/contracts/F-001.json');
  contract.description = 'clarified';
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('revise contract');
  f.ok(['contract', 'accept', 'F-001']);
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  // This is the FIRST real implementation attempt, so it must still get a retry.
  const h2 = change(f, 2, 'b');
  ok0(submit(f, 2, h2));
  const failed = verdict(f, 2, 'pass');
  ok0(failed);
  assert.doesNotMatch(failed.stdout, /budget exhausted/i, 'one real failure is not exhaustion');
  assert.equal(f.attempt(2).state, 'retrying');
  assert.equal(f.feature().attempts.length, 3, 'a third attempt was dispatched');
  assert.equal(f.feature().currentAttempt, 3);
});

test('a verifier error spends the attempt whose implementer ran, and adds no new one', (t) => {
  const f = fixture();
  cleanup(t, f);
  failingAcceptance(f);
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  ok0(submit(f, 1, change(f, 1, 'a')));
  const broken = brokenVerifier(f);
  ok0(verdict(f, 1, 'pass', broken));
  // An error is not a contract defect, so nothing is refunded or mislabelled.
  assert.equal(f.attempt(1).budgetRefunded, undefined, 'an infrastructure error is not labelled a contract defect');
  assert.equal(f.attempt(1).verificationRound, 2, 'the same attempt is being re-verified');
  assert.equal(f.named(f.implName(2)).length, 0, 're-verification dispatches no implementer');
  // At the cap the planner can spend the second, and last, implementation attempt.
  ok0(f.run(['verdict', '--feature', 'F-001', '--sha', f.attempt(1).head, '--result', 'pass', '--summary', 'again'], { taskId: f.attempt(1).evaluatorTaskId, env: broken }));
  assert.equal(f.attempt(1).state, 'error');
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  assert.equal(f.feature().currentAttempt, 2);
  assert.equal(f.feature().attempts.length, 2, 'exactly two implementers in total');
});

test('a stale replay never resurrects an exhausted attempt', (t) => {
  const f = fixture();
  cleanup(t, f);
  failingAcceptance(f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  ok0(verdict(f, 1, 'pass'));
  ok0(submit(f, 2, change(f, 2, 'b')));
  ok0(verdict(f, 2, 'pass'));
  assert.equal(f.feature().state, 'exhausted');
  const a2 = f.attempt(2);
  // The operator reruns attempt 1's verdict after the feature was exhausted.
  const stale = verdict(f, 1, 'pass');
  ok0(stale);
  assert.equal(f.feature().state, 'exhausted', 'the feature was not rewound');
  assert.equal(f.attempt(2).state, 'exhausted', 'the finished attempt was not resurrected');
  assert.equal(f.feature().currentAttempt, 2);
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 1, 'a stale replay notifies nobody new');
});

test('a lost retry dispatch is recovered: attempt 2 actually runs', (t) => {
  const f = fixture();
  cleanup(t, f);
  failingAcceptance(f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  const crashed = verdict(f, 1, 'pass', { FAKE_LH_FAIL_AFTER_CREATE: '1' });
  assert.equal(crashed.status, 4);
  ok0(verdict(f, 1, 'pass'));
  const a2 = f.attempt(2);
  assert.ok(a2.implementTaskId, 'the rerun recorded the a2 task');
  const task = f.state().tasks[a2.implementTaskId];
  assert.equal(task.status, 'running', 'the a2 implementer is running');
  assert.equal(task.topics.length, 1, 'and has a real agent run');
  assert.equal(f.named(f.implName(2)).length, 1, 'without duplicating the task');
});

test('a contract with no acceptance commands never spends an implementer', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = [];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('no acceptance commands');
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const first = verdict(f, 1, 'pass');
  ok0(first);
  assert.match(first.stdout, /no acceptance commands/);
  assert.match(first.stdout, /Re-verifying the same candidate/);
  const second = f.run(['verdict', '--feature', 'F-001', '--sha', f.attempt(1).head, '--result', 'pass', '--summary', 'again'], { taskId: f.attempt(1).evaluatorTaskId });
  ok0(second);
  assert.equal(f.attempt(1).state, 'error');
  assert.equal(f.feature().attempts.length, 1, 'no implementer was added');
  assert.equal(f.named(f.implName(2)).length, 0);
  assert.equal(f.feature().passes, false);
});

test('a corrupt handoffs ledger stops the command instead of being overwritten', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const ledger = path.join(f.root, '.loop', 'handoffs.json');
  fs.writeFileSync(ledger, '{not json');
  const result = verdict(f, 1, 'pass');
  assert.equal(result.status, 4);
  assert.match(result.stderr, /unreadable/);
  assert.equal(fs.readFileSync(ledger, 'utf8'), '{not json', 'the corrupt file is preserved for repair');
});

test('loop contract <id> prints the contract; accept is the only subcommand', (t) => {
  const f = fixture();
  cleanup(t, f);
  const shown = f.ok(['contract', 'F-001']);
  assert.match(shown, /"id": "F-001"/, 'the contract is printed');
  const rendered = f.ok(['contract', 'F-001', '--render']);
  assert.ok(rendered.length > 0);
  // `accept` is refused when there is nothing to accept, but is still recognised.
  const refused = f.run(['contract', 'accept', 'F-001']);
  assert.equal(refused.status, 0, 'accept of a current contract is a no-op, not a usage error');
});

test('a contract edited after accept can be accepted again', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  ok0(verdict(f, 1, 'contract_defect'));
  const revise = () => {
    const contract = f.json('.loop/contracts/F-001.json');
    contract.description = `revised ${Math.random()}`;
    f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
    f.commit('revise contract');
  };
  revise();
  f.ok(['contract', 'accept', 'F-001']);
  revise(); // edited again before the next dispatch
  // `task create` refuses on the changed hash and points at `contract accept`,
  // so that command must be able to succeed.
  const refused = f.run(['task', 'create', 'F-001', '--run']);
  assert.equal(refused.status, 2);
  f.ok(['contract', 'accept', 'F-001']);
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  assert.equal(f.feature().currentAttempt, 2);
});

test('a live attempt whose task was deleted gives an actionable error', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const server = f.state();
  delete server.tasks[f.attempt(1).implementTaskId];
  fs.writeFileSync(path.join(f.root, 'fake-lh', 'state.json'), JSON.stringify(server));
  const result = f.run(['task', 'create', 'F-001', '--run']);
  assert.equal(result.status, 4);
  assert.match(result.stderr, /no longer exists/);
  assert.match(result.stderr, /set that attempt's state to `error`/, 'the message says how to recover');
});

test('rerunning a verdict in the same run does not duplicate the comment', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  ok0(verdict(f, 1, 'pass'));
  const evaluator = f.attempt(1).evaluatorTaskId;
  const before = f.state().tasks[evaluator].comments.length;
  ok0(verdict(f, 1, 'pass'));
  assert.equal(f.state().tasks[evaluator].comments.length, before, 'the same outcome is not commented twice');
});

test('test policy: a test asserting on the text "skip(" is legitimate', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  Object.assign(contract, { paths: ['src/**', 'tests/**'], testPolicy: { newTests: 'forbidden', skipOrOnly: 'forbidden', allowedModifications: ['tests/a.test.js'] } });
  f.write('tests/a.test.js', 'test("a", () => {});\n');
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('existing test');
  dispatch(f);
  // A line that merely mentions "skip(" inside a string is not a disabled test.
  const head = candidate(f, f.attempt(1).worktree, 'tests/a.test.js', 'test("a", () => { expect(helpText).toContain("skip( this"); });\n');
  ok0(submit(f, 1, head));
  assert.equal(f.attempt(1).state, 'verifying', 'the legitimate test change was accepted');
});

test('test policy: a new Go test file is rejected under newTests: forbidden', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  Object.assign(contract, { paths: ['src/**', 'pkg/**'], testPolicy: { newTests: 'forbidden', skipOrOnly: 'forbidden', allowedModifications: [] } });
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('policy');
  dispatch(f);
  const head = candidate(f, f.attempt(1).worktree, 'pkg/foo_test.go', 'package pkg\n\nimport "testing"\n\nfunc TestX(t *testing.T) { t.Skip("off") }\n');
  const result = submit(f, 1, head);
  assert.equal(result.status, 2);
  assert.match(result.stderr, /added test pkg\/foo_test\.go/);
});

test('loop status reports real states and does not propose a dead feature', (t) => {
  const f = fixture();
  cleanup(t, f);
  failingAcceptance(f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  ok0(verdict(f, 1, 'pass'));
  ok0(submit(f, 2, change(f, 2, 'b')));
  ok0(verdict(f, 2, 'pass'));
  const text = f.ok(['status']);
  assert.match(text, /^exhausted\s+F-001/m, 'the real state is shown');
  assert.match(text, /next: nothing ready to dispatch/);
  assert.doesNotMatch(text, /next: F-001/, 'an exhausted feature is not proposed as next');
  assert.match(text, /needs decision: F-001 is exhausted/);
});

// ── the lock: overlapping end commands must not race ──────────────────────────

/** Start a loop command and resolve when it exits, so two can run at once. */
const spawnLoop = (f, args, taskId) => new Promise((resolve) => {
  const child = spawn(process.execPath, [loop, ...args], { cwd: f.root, env: f.envFor(taskId) });
  let stdout = '';
  let stderr = '';
  child.stdout.on('data', (chunk) => { stdout += chunk; });
  child.stderr.on('data', (chunk) => { stderr += chunk; });
  child.on('exit', (status) => resolve({ status, stdout, stderr }));
});

test('two submits starting at the same moment create one evaluator', async (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = change(f, 1, 'x');
  const args = ['submit', '--feature', 'F-001', '--base', f.attempt(1).base, '--head', head];
  const implementer = f.attempt(1).implementTaskId;
  const results = await Promise.all([spawnLoop(f, args, implementer), spawnLoop(f, args, implementer)]);
  assert.deepEqual(results.map((r) => r.status), [0, 0], results.map((r) => `${r.status}: ${r.stderr}`).join('\n'));
  // If their lock attempts overlapped, the loser says so. They may also not overlap
  // at all, in which case neither waits — that is not a failure, so this is not
  // asserted as exactly one. The invariants below are what matter.
  assert.ok(results.filter((r) => /waiting for another loop command/.test(r.stderr)).length <= 1);
  assert.equal(f.named(f.evalName(1)).length, 1, 'exactly one evaluator task exists');
  assert.equal(f.attempt(1).state, 'verifying');
  assert.equal(f.attempt(1).evaluatorTaskId, f.named(f.evalName(1))[0].id, 'the ledger names the task that exists');
});

test('two verdicts starting at the same moment notify the planner once', async (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = change(f, 1, 'x');
  ok0(submit(f, 1, head));
  const evaluator = f.attempt(1).evaluatorTaskId;
  const args = ['verdict', '--feature', 'F-001', '--sha', f.attempt(1).head, '--result', 'pass', '--summary', 'ok'];
  const results = await Promise.all([spawnLoop(f, args, evaluator), spawnLoop(f, args, evaluator)]);
  assert.deepEqual(results.map((r) => r.status), [0, 0], results.map((r) => `${r.status}: ${r.stderr}`).join('\n'));
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 1, 'one planner notification');
  assert.equal(f.state().tasks[evaluator].comments.length, 1, 'one comment');
  assert.equal(f.feature().passes, true);
  assert.equal(f.git('rev-parse', 'HEAD'), f.attempt(1).head);
  assert.doesNotMatch(results.map((r) => r.stdout).join('\n'), /Fast-forward failed/, 'no false error from a racing merge');
});


// ── fourth review: the remaining ways a gate could fail open ──────────────────

test('a failing command in a `;` list fails acceptance', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  // `bash -o pipefail` covers pipelines but not lists: without `-e` the status is
  // the last command's, so this would be recorded as a pass.
  contract.acceptance.commands = ['node -e "process.exit(1)"; node -e "process.exit(0)"'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('acceptance uses a list');
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const result = verdict(f, 1, 'pass');
  ok0(result);
  assert.match(result.stdout, /FAIL/, 'the failing command is not hidden by the list');
  assert.equal(f.feature().passes, false);
  assert.notEqual(f.git('rev-parse', 'HEAD'), f.attempt(1).head, 'nothing landed');
});

test('a retry whose task was registered but never started is dispatched on rerun', (t) => {
  const f = fixture();
  cleanup(t, f);
  failingAcceptance(f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  // The retry creates attempt 2's task, then the client dies before registering it.
  assert.equal(verdict(f, 1, 'pass', { FAKE_LH_FAIL_AFTER_CREATE: '1' }).status, 4);
  const a2Task = f.named(f.implName(2))[0];
  assert.ok(a2Task, 'the server created the a2 task');
  // Construct the state a crash between register and start leaves: the ledger holds
  // the task id, but the task is still in the backlog with no agent run.
  const state = f.json('.loop/features.json');
  const feature = state.features.find((item) => item.id === 'F-001');
  const a2 = feature.attempts.find((item) => item.number === 2);
  a2.implementTaskId = a2Task.id;
  a2.state = 'implementing';
  feature.currentAttempt = 2;
  f.write('.loop/features.json', `${JSON.stringify(state, null, 2)}\n`);
  assert.equal(f.state().tasks[a2Task.id].status, 'backlog');
  assert.equal(f.state().tasks[a2Task.id].topics.length, 0);
  // A task id is not proof of dispatch, so the rerun must start it, not claim it is done.
  const rerun = verdict(f, 1, 'pass');
  ok0(rerun);
  assert.doesNotMatch(rerun.stdout, /later attempt is finished/);
  const after = f.state().tasks[a2Task.id];
  assert.equal(after.status, 'running', 'the a2 implementer is running');
  assert.equal(after.topics.length, 1, 'and has an agent run');
  assert.equal(f.named(f.implName(2)).length, 1, 'without duplicating the task');
});

// ── re-verification rounds ────────────────────────────────────────────────────

test('a superseded verification round cannot act', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  ok0(verdict(f, 1, 'pass', brokenVerifier(f)));
  assert.equal(f.attempt(1).verificationRound, 2);
  // Round 1's agent reruns its verdict after that round was superseded.
  const stale = verdictAs(f, 1, 1, 'pass', brokenVerifier(f));
  ok0(stale);
  assert.match(stale.stdout, /round 2 is current/);
  // It must do NO work at all: no evaluation, no receipt, no state change. The
  // weaker version of this test passed even when the round evaluated as round 2.
  assert.doesNotMatch(stale.stdout, /ERROR|PASS/);
  assert.equal(f.attempt(1).state, 'verifying', 'the state was not touched');
  const r2Receipt = path.join(f.root, '.loop', 'evaluations', `F-001-a1-r2-${f.attempt(1).head.slice(0, 12)}.json`);
  assert.equal(fs.existsSync(r2Receipt), false, 'the stale round wrote no receipt');
  assert.equal(f.attempt(1).verificationRound, 2, 'no third round was created');
  assert.equal(f.attempt(1).verifications.length, 2);
  assert.equal(f.named(f.evalName(1, 'F-001', 3)).length, 0);
});

test('a lost create response for a re-verification is recovered by name', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  const broken = brokenVerifier(f);
  const crashed = verdict(f, 1, 'pass', { ...broken, FAKE_LH_FAIL_AFTER_CREATE: '1' });
  assert.equal(crashed.status, 4);
  assert.equal(f.named(f.evalName(1, 'F-001', 2)).length, 1, 'the server created one round-2 task');
  assert.equal(f.attempt(1).verificationRound, 1, 'round 2 was not registered before the crash');
  // Rerunning the round-1 verdict resumes the handoff instead of making a second task.
  const rerun = verdictAs(f, 1, 1, 'pass', broken);
  ok0(rerun);
  assert.equal(f.named(f.evalName(1, 'F-001', 2)).length, 1, 'the created task was reused');
  const round2 = f.attempt(1).verifications.find((item) => item.round === 2);
  assert.ok(round2, 'round 2 is registered');
  assert.equal(f.state().tasks[round2.taskId].topics.length, 1, 'and has a real agent run');
  assert.equal(f.attempt(1).state, 'verifying');
});

test('a re-verification that passes lands the same candidate', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  const head = f.attempt(1).head;
  ok0(verdict(f, 1, 'pass', brokenVerifier(f)));
  // The environment is fixed, so round 2 does the real evaluation.
  const second = verdict(f, 1, 'pass');
  ok0(second);
  assert.match(second.stdout, /PASS/);
  assert.equal(f.feature().passes, true);
  assert.equal(f.git('rev-parse', 'HEAD'), head, 'the same SHA landed');
  assert.equal(f.feature().attempts.length, 1, 'one implementer did all of it');
  const receipts = fs.readdirSync(path.join(f.root, '.loop', 'evaluations')).filter((name) => name.endsWith('.json') && name.includes(head.slice(0, 12)));
  assert.equal(receipts.length, 2, 'each round kept its own receipt');
  assert.ok(receipts.some((name) => /-r2-/.test(name)), 'round 2 is named for its round');
});

test('maxVerifications: 1 restores the first error being terminal', (t) => {
  const f = fixture();
  cleanup(t, f);
  const cfg = f.json('.loop/config.json');
  cfg.maxVerifications = 1;
  f.write('.loop/config.json', `${JSON.stringify(cfg, null, 2)}\n`);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  const result = verdict(f, 1, 'pass', brokenVerifier(f));
  ok0(result);
  assert.match(result.stdout, /No verification rounds left/);
  assert.equal(f.attempt(1).state, 'error');
  assert.equal(f.attempt(1).verifications.length, 1, 'no re-verification round');
  assert.equal(f.state().notified.filter((n) => n.via === 'notify').length, 1);
});

// ── gate semantics and stopped tasks ─────────────────────────────────────────

test('a pipeline whose consumer stops early is a failure, not a pass', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  // `pipefail` reports 141 because `head` closes the pipe. 141 proves only that
  // some stage died of SIGPIPE — it cannot be told apart from a producer killed
  // before its own failing exit — so the gate must fail closed.
  contract.acceptance.commands = ['seq 100000 | head -1'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('acceptance closes the pipe early');
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const result = verdict(f, 1, 'pass');
  ok0(result);
  assert.match(result.stdout, /FAIL/, 'a 141 is not treated as a pass');
  assert.equal(f.feature().passes, false, 'nothing landed');
  assert.notEqual(f.git('rev-parse', 'HEAD'), f.attempt(1).head);
});

test('an acceptance command that exits 141 is a failure, not a pass', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = ['exit 141'];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('acceptance exits 141');
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const result = verdict(f, 1, 'pass');
  ok0(result);
  assert.match(result.stdout, /FAIL/);
  assert.equal(f.feature().passes, false, 'an explicit 141 cannot land a candidate');
});

test('a next task left paused is resumed instead of being reported as dispatched', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const evaluator = f.attempt(1).evaluatorTaskId;
  const before = f.state().tasks[evaluator].topics.length;
  const firstEntry = Object.values(f.json('.loop/handoffs.json')).find((item) => item.task?.id === evaluator);
  assert.equal(firstEntry?.resumedAt, undefined, 'a first dispatch is not a resume');
  // The evaluator's run ended without the end command, so LobeHub paused it.
  const server = f.state();
  server.tasks[evaluator].status = 'paused';
  fs.writeFileSync(path.join(f.root, 'fake-lh', 'state.json'), JSON.stringify(server));
  ok0(submit(f, 1, f.attempt(1).head));
  const after = f.state().tasks[evaluator];
  assert.equal(after.status, 'running', 'the paused evaluator was restarted');
  assert.equal(after.topics.length, before + 1, 'and a new agent run was triggered');
  const ledger = f.json('.loop/handoffs.json');
  const entry = Object.values(ledger).find((item) => item.task?.id === evaluator);
  assert.ok(entry?.resumedAt, 'the handoff records that it resumed a stopped task');
});

test('a clean worktree on the wrong branch is refused at dispatch', (t) => {
  const f = fixture();
  cleanup(t, f);
  const base = f.git('rev-parse', 'HEAD');
  // A pristine worktree at exactly the base, but on an unrelated branch. Adopting
  // it used to succeed here and fail only later, at `submit`.
  f.git('worktree', 'add', '-b', 'feature/other', path.join(f.root, '.loop', 'worktrees', 'F-001-a1'), base);
  const result = f.run(['task', 'create', 'F-001', '--run']);
  assert.equal(result.status, 4);
  assert.match(result.stderr, /worktree on feature\/other/);
  assert.equal(f.named(f.implName(1)).length, 0, 'nothing was dispatched');
});

test('task create can resume a re-verification whose dispatch was lost', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  const crashed = verdict(f, 1, 'pass', { ...brokenVerifier(f), FAKE_LH_FAIL_AFTER_CREATE: '1' });
  assert.equal(crashed.status, 4);
  assert.equal(f.attempt(1).state, 'reverifying');
  // The planner runs outside any task. This used to fail with
  // "LOBEHUB_TASK_ID is required", so the documented recovery was impossible.
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  const round2 = f.attempt(1).verifications.find((item) => item.round === 2);
  assert.ok(round2, 'round 2 is registered');
  assert.equal(f.state().tasks[round2.taskId].topics.length, 1, 'and has a real agent run');
  assert.equal(f.attempt(1).state, 'verifying');
});

test('a resume that crashed before its run is repaired, not reported as dispatched', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const evaluator = f.attempt(1).evaluatorTaskId;
  const implementer = f.attempt(1).implementTaskId;
  const server = f.state();
  server.tasks[evaluator].status = 'paused';
  fs.writeFileSync(path.join(f.root, 'fake-lh', 'state.json'), JSON.stringify(server));
  // `start` flips the status, then dies before triggering the run.
  const crashed = f.run(['submit', '--feature', 'F-001', '--base', f.attempt(1).base, '--head', f.attempt(1).head], { taskId: implementer, env: { FAKE_LH_FAIL_AFTER_START: '1' } });
  assert.equal(crashed.status, 4);
  const afterCrash = f.state().tasks[evaluator];
  assert.equal(afterCrash.status, 'running');
  const runsBefore = afterCrash.topics.length;
  // The rerun must start a NEW run, not declare success over the old one.
  ok0(f.run(['submit', '--feature', 'F-001', '--base', f.attempt(1).base, '--head', f.attempt(1).head], { taskId: implementer }));
  assert.equal(f.state().tasks[evaluator].topics.length, runsBefore + 1, 'a new agent run was triggered');
});


// ── the planner can grant more attempts, on the record ───────────────────────

test('the planner can grant an exhausted feature another attempt', (t) => {
  const f = fixture();
  cleanup(t, f);
  failingAcceptance(f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  ok0(verdict(f, 1, 'pass'));
  ok0(submit(f, 2, change(f, 2, 'b')));
  ok0(verdict(f, 2, 'pass'));
  assert.equal(f.feature().state, 'exhausted');
  const refused = f.run(['task', 'create', 'F-001', '--run']);
  assert.equal(refused.status, 4);
  assert.match(refused.stderr, /feature extend/, 'the refusal names the way forward');
  // Grant one more, with a reason that is recorded next to the attempts.
  ok0(f.run(['feature', 'extend', 'F-001', '--by', '1', '--reason', 'still worth doing']));
  assert.equal(f.feature().state, 'open');
  assert.equal(f.feature().extraAttempts, 1);
  assert.equal(f.feature().extensions.at(-1).reason, 'still worth doing');
  // The global cap is untouched: the grant is for this feature only.
  assert.equal(f.json('.loop/config.json').maxAttempts, 2);
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  assert.equal(f.feature().currentAttempt, 3);
  assert.equal(f.feature().attempts.length, 3);
});

test('an extension needs a reason, a positive count, and a finished feature', (t) => {
  const f = fixture();
  cleanup(t, f);
  failingAcceptance(f);
  dispatch(f);
  // A feature that is still working cannot be extended.
  const wrongState = f.run(['feature', 'extend', 'F-001', '--by', '1', '--reason', 'x']);
  assert.equal(wrongState.status, 4);
  assert.match(wrongState.stderr, /only an exhausted or errored feature/);
  ok0(submit(f, 1, change(f, 1, 'a')));
  ok0(verdict(f, 1, 'pass'));
  ok0(submit(f, 2, change(f, 2, 'b')));
  ok0(verdict(f, 2, 'pass'));
  const noReason = f.run(['feature', 'extend', 'F-001', '--by', '1']);
  assert.equal(noReason.status, 2);
  assert.match(noReason.stderr, /--reason is required/);
  const zero = f.run(['feature', 'extend', 'F-001', '--by', '0', '--reason', 'x']);
  assert.equal(zero.status, 2);
  const tooMany = f.run(['feature', 'extend', 'F-001', '--by', '11', '--reason', 'x']);
  assert.equal(tooMany.status, 2);
  assert.equal(f.feature().extraAttempts, undefined, 'a refused extension changes nothing');
  assert.equal(f.feature().state, 'exhausted');
});

test('an extension also raises the retry gate, not only task create', (t) => {
  const f = fixture();
  cleanup(t, f);
  failingAcceptance(f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'a')));
  ok0(verdict(f, 1, 'pass'));
  ok0(submit(f, 2, change(f, 2, 'b')));
  ok0(verdict(f, 2, 'pass'));
  ok0(f.run(['feature', 'extend', 'F-001', '--by', '2', '--reason', 'two more']));
  ok0(f.run(['task', 'create', 'F-001', '--run']));
  assert.equal(f.feature().currentAttempt, 3);
  ok0(submit(f, 3, change(f, 3, 'c')));
  const failed = verdict(f, 3, 'pass');
  ok0(failed);
  // spent = 3, budget = 2 + 2 = 4: this failure still gets a retry.
  assert.doesNotMatch(failed.stdout, /budget exhausted/i);
  assert.equal(f.feature().currentAttempt, 4);
  assert.equal(f.feature().attempts.length, 4);
});

test('a resume that crashed after triggering the run does not dispatch twice', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const evaluator = f.attempt(1).evaluatorTaskId;
  const implementer = f.attempt(1).implementTaskId;
  const server = f.state();
  server.tasks[evaluator].status = 'paused';
  fs.writeFileSync(path.join(f.root, 'fake-lh', 'state.json'), JSON.stringify(server));
  const resume = () => f.run(['submit', '--feature', 'F-001', '--base', f.attempt(1).base, '--head', f.attempt(1).head], { taskId: implementer });
  // The crash lands AFTER the run was added: status and run both changed.
  const crashed = f.run(['submit', '--feature', 'F-001', '--base', f.attempt(1).base, '--head', f.attempt(1).head], { taskId: implementer, env: { FAKE_LH_FAIL_AFTER_RUN: '1' } });
  assert.equal(crashed.status, 4);
  const afterCrash = f.state().tasks[evaluator].topics.length;
  assert.equal(afterCrash, 2, 'the run was triggered before the crash');
  // The rerun must use the persisted count, so it does not trigger a third run.
  ok0(resume());
  assert.equal(f.state().tasks[evaluator].topics.length, 2, 'exactly one run for one resume');
});

test('a command may opt in to SIGPIPE, and only that command', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  // The object form is the author saying "this consumer closes the pipe on purpose".
  contract.acceptance.commands = [{ command: 'seq 100000 | head -1', allowSigpipe: true }];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('acceptance opts in to sigpipe');
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const result = verdict(f, 1, 'pass');
  ok0(result);
  assert.match(result.stdout, /PASS/);
  assert.equal(f.feature().passes, true, 'the opt-in applies to its own command');
});

test('the object acceptance form renders and verifies, not just verdict', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = [{ command: 'seq 100000 | head -1', allowSigpipe: true }];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('object acceptance form');
  // Rendering must show the command, not [object Object].
  ok0(f.run(['contract', 'F-001', '--render']));
  const md = fs.readFileSync(path.join(f.root, '.loop', 'contracts', 'F-001.md'), 'utf8');
  assert.match(md, /seq 100000 \| head -1/);
  assert.doesNotMatch(md, /\[object Object\]/);
  // The CLI-only verify path must run the command, not the object.
  const head = f.git('rev-parse', 'HEAD');
  const verified = f.run(['verify', 'F-001', '--sha', head]);
  ok0(verified);
  const receipt = JSON.parse(fs.readFileSync(path.join(f.root, '.loop', 'evaluations', `F-001-${head.slice(0, 12)}.json`), 'utf8'));
  assert.equal(receipt.result, 'pass', 'the opted-in command passes under verify too');
  assert.equal(receipt.commands[0].command, 'seq 100000 | head -1', 'the receipt records the command text');
});

test('an acceptance entry with no command fails closed', (t) => {
  const f = fixture();
  cleanup(t, f);
  const contract = f.json('.loop/contracts/F-001.json');
  contract.acceptance.commands = [{ command: '' }];
  f.write('.loop/contracts/F-001.json', `${JSON.stringify(contract, null, 2)}\n`);
  f.commit('empty acceptance entry');
  dispatch(f);
  ok0(submit(f, 1, change(f, 1, 'x')));
  const result = verdict(f, 1, 'pass');
  ok0(result);
  assert.match(result.stdout, /empty acceptance command/);
  assert.equal(f.feature().passes, false, 'an empty command cannot pass');
});

// ── serialisation is the kernel's job ────────────────────────────────────────

test('two overlapping submits are serialised, producing one evaluator', (t) => {
  const f = fixture();
  cleanup(t, f);
  dispatch(f);
  const head = change(f, 1, 'x');
  const base = f.attempt(1).base;
  const cmd = `${process.execPath} ${loop} submit --feature F-001 --base ${base} --head ${head}`;
  const result = spawnSync('sh', ['-c', `${cmd} & ${cmd}; wait`], { cwd: f.root, encoding: 'utf8', env: f.envFor(f.attempt(1).implementTaskId) });
  assert.equal(result.status, 0, result.stderr);
  assert.equal(f.named(f.evalName(1)).length, 1, 'one candidate, one evaluator');
});

test('a locked command reports the wait limit instead of running alongside', (t) => {
  const f = fixture();
  cleanup(t, f);
  const lockDir = path.join(f.root, '.loop', 'locks');
  fs.mkdirSync(lockDir, { recursive: true });
  const lockFile = path.join(lockDir, 'ledger.lock');
  const holder = spawn('flock', ['-x', lockFile, '-c', 'sleep 3'], { stdio: 'ignore' });
  t.after(() => { try { holder.kill('SIGKILL'); } catch { /* already gone */ } });
  spawnSync('sh', ['-c', 'sleep 0.3']);
  const result = f.run(['feature', 'add', 'Blocked'], { env: { LOOP_LOCK_WAIT_MS: '300' } });
  assert.notEqual(result.status, 0, 'it did not run while the lock was held');
  assert.match(result.stderr, /another loop command is running/);
  assert.equal(f.json('.loop/features.json').features.some((x) => x.title === 'Blocked'), false);
  holder.kill('SIGKILL');
});
