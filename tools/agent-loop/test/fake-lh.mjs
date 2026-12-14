#!/usr/bin/env node
/**
 * Fake `lh` for tests. It models the behaviours of the real CLI that the loop
 * depends on, rather than being a happy-path stub:
 *   - `task start` sets `running` FIRST, then triggers a run (and can be made to fail between the two)
 *   - `task start` returns early WITHOUT triggering when the task is already `running`
 *   - `task complete` inside a run only requests completion; the task is finalized when the run ends
 *   - `task view` reports a `parent` object; `task list` reports `parentTaskId`
 *   - `task topic list` exposes the operationId that proves a run was dispatched
 *   - a task with an origin notifies that origin when it finishes
 *   - `notify` is recorded, so "who woke the planner" is testable
 *
 * Fault injection is one-shot: a flag fires on the first matching call and is
 * then consumed, like a transient fault, so the rerun in the same test succeeds.
 */
import fs from 'node:fs';
import path from 'node:path';

const args = process.argv.slice(2);
const root = process.env.FAKE_LH_ROOT;
const statePath = path.join(root, 'state.json');
const state = fs.existsSync(statePath) ? JSON.parse(fs.readFileSync(statePath, 'utf8')) : { seq: 0, tasks: {}, calls: [], notified: [], fired: [] };
// Written through a temporary name and renamed, so a concurrent reader never sees
// a half-written state file. Two processes can still lose an update (the fake is
// not a database), but every file it leaves behind is valid JSON.
const save = () => {
  const tmp = `${statePath}.${process.pid}.tmp`;
  fs.writeFileSync(tmp, `${JSON.stringify(state, null, 2)}\n`);
  fs.renameSync(tmp, statePath);
};
const option = (name) => { const index = args.indexOf(name); return index < 0 ? undefined : args[index + 1]; };
const fail = (message) => { console.error(message); process.exit(1); };
const [group, action] = args;
// `task <action> <id>` for most actions, but `task topic list <id>` and `task list`.
const id = action === 'topic' ? args[3] : args[2];
const flagFor = { create: 'FAIL_AFTER_CREATE', start: 'FAIL_AFTER_START', comment: 'FAIL_AFTER_COMMENT', complete: 'FAIL_AFTER_COMPLETE', run: 'FAIL_AFTER_RUN' };
/** Fire an injected fault once per flag; afterwards the command behaves normally. */
const inject = (name) => {
  const flag = flagFor[name];
  if (!flag || process.env[`FAKE_LH_${flag}`] !== '1' || state.fired.includes(flag)) return false;
  state.fired.push(flag);
  save();
  return true;
};
if (group === 'notify') {
  state.calls.push(args);
  state.notified.push({ agentId: option('--agent-id'), topicId: option('--topic'), content: option('-c'), via: 'notify' });
  save();
  console.log(JSON.stringify({ success: true }));
} else if (group !== 'task') fail(`unsupported fake lh command: ${args.join(' ')}`);
else if (action === 'create') {
  state.seq += 1;
  const task = {
    id: `task_fake${state.seq}`,
    identifier: `T-${state.seq}`,
    name: option('-n'),
    instruction: option('-i'),
    assigneeAgentId: option('--agent'),
    origin: option('--origin-agent') ? { agentId: option('--origin-agent'), topicId: option('--origin-topic') } : null,
    status: 'backlog',
    parentTaskId: null,
    parent: null,
    comments: [],
    topics: [],
  };
  state.tasks[task.id] = task;
  save();
  // The server created the task; the client may die before it hears back.
  if (inject('create')) process.exit(70);
  console.log(JSON.stringify(task));
} else if (action === 'list') {
  state.calls.push(args);
  save();
  // Mirrors the real CLI: `--root` keeps only top-level tasks, `-L`/`--offset`
  // page, a bare JSON array is returned, and a limit above 500 is rejected.
  // honouring paging here is what lets a large workspace be searched without
  // the client spinning forever on an unbounded page.
  const limit = Number(option('-L') ?? option('--limit') ?? 50);
  if (limit > 500) fail(`limit must be <= 500 (got ${limit})`);
  const offset = Number(option('--offset') ?? 0);
  const visible = args.includes('--root')
    ? Object.values(state.tasks).filter((task) => !task.parent && !task.parentTaskId)
    : Object.values(state.tasks);
  console.log(JSON.stringify(visible.slice(offset, offset + limit)));
} else if (action === 'view') {
  const task = state.tasks[id];
  if (!task) fail(`missing ${id}`);
  // Mirrors the real `task view`: a `parent` object or null, and no `parentTaskId`.
  const { parentTaskId, ...rest } = task;
  save();
  console.log(JSON.stringify(rest));
} else if (action === 'topic') {
  const task = state.tasks[id];
  if (!task) fail(`missing ${id}`);
  save();
  console.log(JSON.stringify(task.topics));
} else if (action === 'start') {
  const task = state.tasks[id];
  if (!task) fail(`missing ${id}`);
  // Real CLI: already running means return early, with no run triggered.
  if (task.status === 'running') { save(); console.log(JSON.stringify(task)); process.exit(0); }
  // Real CLI: the status flips to running BEFORE the run is triggered.
  task.status = 'running';
  save();
  if (inject('start')) process.exit(70); // status changed, run never triggered
  trigger(task);
  save();
  // The run exists, then the process dies: the crash point the resume logic must
  // survive, distinct from FAIL_AFTER_START (status changed, no run).
  if (inject('run')) process.exit(70);
  console.log(JSON.stringify(task));
} else if (action === 'run') {
  const task = state.tasks[id];
  if (!task) fail(`missing ${id}`);
  if (inject('run')) process.exit(70);
  trigger(task);
  save();
  console.log(JSON.stringify({ success: true }));
} else if (action === 'comment') {
  const task = state.tasks[id];
  if (!task) fail(`missing ${id}`);
  task.comments.push(option('-m'));
  save();
  if (inject('comment')) process.exit(70);
  console.log('Comment added.');
} else if (action === 'complete') {
  const task = state.tasks[id];
  if (!task) fail(`missing ${id}`);
  if (process.env.LOBEHUB_TASK_ID !== id) fail(`fake current task mismatch: ${process.env.LOBEHUB_TASK_ID} != ${id}`);
  // Real CLI inside the task's own run: completion is DEFERRED until the run ends.
  task.completionRequested = true;
  save();
  if (inject('complete')) process.exit(70);
  console.log(`Task ${task.identifier} completion requested. It will be finalized when the current run finishes.`);
} else fail(`unsupported fake lh task action: ${action}`);

function trigger(task) {
  state.seq += 1;
  const topic = { id: `tpc_fake${state.seq}`, operationId: `op_fake${state.seq}`, status: 'running', seq: task.topics.length + 1 };
  task.topics.push(topic);
  task.status = 'running';
  return topic;
}
