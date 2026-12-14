import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import test from 'node:test';

const kit = path.resolve(import.meta.dirname, '..');
const loop = path.join(kit, 'bin', 'loop.mjs');
const fakeLh = path.join(kit, 'test', 'fake-lh.mjs');

/** A loop repository wired to a fake LobeHub workspace, with a real paging `task list`. */
function workspace() {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'loop-many-'));
  const fakeRoot = path.join(root, 'fake-lh');
  fs.mkdirSync(fakeRoot);
  const lh = path.join(fakeRoot, 'lh');
  fs.writeFileSync(lh, `#!/bin/sh\nexec ${JSON.stringify(process.execPath)} ${JSON.stringify(fakeLh)} "$@"\n`, { mode: 0o755 });
  const env = (taskId, extra = {}) => ({ ...process.env, LOOP_LH: lh, FAKE_LH_ROOT: fakeRoot, ...(taskId ? { LOBEHUB_TASK_ID: taskId } : {}), ...extra });
  const sh = (cmd, args, e = process.env) => spawnSync(cmd, args, { cwd: root, encoding: 'utf8', env: e, timeout: 30_000 });
  const run = (args, taskId) => sh(process.execPath, [loop, ...args], env(taskId));
  const git = (...a) => { const r = sh('git', a); if (r.status !== 0) throw new Error(r.stderr); return r.stdout.trim(); };
  const write = (f, c) => { fs.mkdirSync(path.dirname(path.join(root, f)), { recursive: true }); fs.writeFileSync(path.join(root, f), c); };
  const commit = (m) => { sh('git', ['add', '-A']); sh('git', ['commit', '-qm', m]); };
  const J = (f) => JSON.parse(fs.readFileSync(path.join(root, f), 'utf8'));
  const serverPath = path.join(fakeRoot, 'state.json');
  const server = () => (fs.existsSync(serverPath) ? J('fake-lh/state.json') : { seq: 0, tasks: {}, notified: [], calls: [], fired: [] });
  const saveServer = (state) => fs.writeFileSync(serverPath, JSON.stringify(state));

  git('init', '-q', '-b', 'main'); git('config', 'user.email', 'a@b'); git('config', 'user.name', 'a');
  fs.mkdirSync(path.join(root, 'src')); write('README.md', 'x\n'); write('src/.keep', ''); commit('init');
  assert.equal(run(['init', '--project', 'many']).status, 0);
  const cfg = J('.loop/config.json');
  Object.assign(cfg, { agents: { implementer: 'i', evaluator: 'e', planner: 'p' }, lobe: { enabled: true, originAgent: 'p', originTopic: 'tp' }, maxAttempts: 2 });
  write('.loop/config.json', JSON.stringify(cfg));
  assert.equal(run(['feature', 'add', 'F']).status, 0);
  const c = J('.loop/contracts/F-001.json');
  c.paths = ['src/**']; c.acceptance.commands = ['node -e "process.exit(0)"'];
  write('.loop/contracts/F-001.json', JSON.stringify(c)); commit('contract');
  /** Pre-existing unrelated tasks, as a shared workspace would have. */
  /**
   * Add `count` unrelated tasks, as a shared workspace would already have.
   * The server's task counter is advanced past them so a task the loop later
   * creates can never collide with a seeded id.
   */
  let seeded = 0;
  const seed = (count) => {
    const state = server();
    state.calls ??= [];
    state.fired ??= [];
    for (let index = 0; index < count; index++) {
      const id = `task_noise${seeded++}`;
      state.tasks[id] = { id, identifier: `N-${seeded}`, name: `unrelated task ${seeded}`, status: 'backlog', parent: null, parentTaskId: null, topics: [], comments: [] };
    }
    state.seq = Math.max(state.seq || 0, seeded);
    saveServer(state);
  };
  return { root, run, git, write, commit, J, server, seed, env, sh };
}

test('a workspace with more than 100 tasks is paged, not spun through forever', (t) => {
  const f = workspace();
  t.after(() => fs.rmSync(f.root, { recursive: true, force: true }));
  f.seed(250);
  // The dispatch itself must complete, because by-name lookup has to page.
  const dispatched = f.run(['task', 'create', 'F-001', '--run']);
  assert.equal(dispatched.status, 0, `${dispatched.stdout}\n${dispatched.stderr}`);
  const feature = f.J('.loop/features.json').features[0];
  assert.equal(feature.attempts[0].state, 'implementing');
  // And it created exactly one task rather than one per page.
  const mine = Object.values(f.server().tasks).filter((task) => /F-001 · implement · a1/.test(task.name));
  assert.equal(mine.length, 1);
});

test('a lost create response is recovered by name even when the task is several pages back', (t) => {
  const f = workspace();
  t.after(() => fs.rmSync(f.root, { recursive: true, force: true }));
  f.seed(30);
  // First dispatch creates the task, then the client "loses" the response.
  const crashed = f.run(['task', 'create', 'F-001', '--run'], null);
  const created = Object.values(f.server().tasks).filter((task) => /F-001 · implement · a1/.test(task.name));
  assert.equal(created.length, 1);
  // Bury it: 180 newer tasks push it past the first two pages.
  f.seed(180);
  const rerun = f.run(['task', 'create', 'F-001', '--run']);
  assert.equal(rerun.status, 0, `${rerun.stdout}\n${rerun.stderr}`);
  const mine = Object.values(f.server().tasks).filter((task) => /F-001 · implement · a1/.test(task.name));
  assert.equal(mine.length, 1, 'the buried task was reused, not duplicated');
  assert.equal(f.J('.loop/features.json').features[0].attempts[0].implementTaskId, created[0].id);
});

test('the fake list honours --root, -L and --offset like the real CLI', (t) => {
  const f = workspace();
  t.after(() => fs.rmSync(f.root, { recursive: true, force: true }));
  f.seed(7);
  const state = f.server();
  state.tasks.task_sub = { id: 'task_sub', identifier: 'S-1', name: 'a subtask', status: 'backlog', parent: { id: 'task_noise0' }, topics: [], comments: [] };
  fs.writeFileSync(path.join(f.root, 'fake-lh', 'state.json'), JSON.stringify(state));
  // The shim needs the fixture's environment (LOOP_LH, FAKE_LH_ROOT); `sh` defaults to the real one.
  const list = (args) => JSON.parse(f.sh(f.env().LOOP_LH, ['task', 'list', '--json', ...args], f.env()).stdout);
  assert.equal(list(['-L', '3', '--offset', '0']).length, 3);
  assert.equal(list(['-L', '3', '--offset', '3']).length, 3);
  assert.equal(list(['-L', '3', '--offset', '7']).length, 1);
  assert.equal(list([]).length, 8, 'default page size 50 returns all 8');
  assert.equal(list(['--root']).length, 7, 'a subtask is excluded by --root');
  const tooBig = f.sh(f.env().LOOP_LH, ['task', 'list', '--json', '-L', '501'], f.env());
  assert.notEqual(tooBig.status, 0, 'a limit above 500 is rejected');
});
