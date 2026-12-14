import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { createHandoff, LoopError } from '../bin/handoff.mjs';

/** An in-memory LobeHub that behaves like the real CLI for the behaviours the handoff relies on. */
function fakeServer() {
  const state = { seq: 0, tasks: {}, notified: [] };
  const task = (id) => state.tasks[id];
  const server = {
    state,
    createTask: (input) => { state.seq += 1; const t = { id: `task_${state.seq}`, identifier: `T-${state.seq}`, name: input.name, status: 'backlog', parent: null, topics: [], origin: input.originAgent ? { agentId: input.originAgent } : null }; state.tasks[t.id] = t; return { id: t.id, identifier: t.identifier }; },
    findTaskByName: (name) => { const t = Object.values(state.tasks).find((x) => x.name === name); return t ? { id: t.id, identifier: t.identifier } : null; },
    view: (id) => { if (!task(id)) throw new LoopError(`missing ${id}`, 4); return task(id); },
    topics: (id) => task(id).topics,
    start: (id) => { const t = task(id); if (t.status === 'running') return; t.status = 'running'; server.trigger(id); },
    trigger: (id) => { const t = task(id); t.status = 'running'; state.seq += 1; t.topics.push({ operationId: `op_${state.seq}` }); },
    comment: () => {},
    complete: () => {},
    notify: (input) => { state.notified.push(input); },
    /** LobeHub finalizes a deferred completion when the run ends. */
    settle: (id) => { const t = task(id); if (t) t.status = 'completed'; },
  };
  return server;
}
const next = { name: 'F-001 · evaluate · a1', instruction: 'sha', agentId: 'agt_eval' };
const make = (server, currentTaskId = 'task_caller') => createHandoff({
  statePath: path.join(server.dir, 'handoffs.json'),
  lh: server,
  env: { LOBEHUB_TASK_ID: currentTaskId },
});
function fixture() {
  const server = fakeServer();
  server.dir = fs.mkdtempSync(path.join(os.tmpdir(), 'loop-handoff-'));
  // The calling task exists on the server too: the handoff reads its real status
  // before commenting on or completing it. It does not consume the task counter.
  server.state.tasks.task_caller = { id: 'task_caller', identifier: 'T-0', name: 'caller', status: 'running', parent: null, topics: [{ operationId: 'op_caller' }] };
  return server;
}
const advance = (server, extra = {}) => make(server, extra.currentTaskId).advance({
  key: 'F-001:a1:evaluate:h',
  next,
  comment: 'accepted',
  register: () => {},
  ...extra,
});

test('creates, dispatches, then comments on and completes the caller, in that order', () => {
  const server = fixture();
  const calls = [];
  for (const name of ['createTask', 'start', 'comment', 'complete']) {
    const original = server[name];
    server[name] = (...a) => { calls.push(name); return original(...a); };
  }
  const result = advance(server);
  assert.equal(result.task.id, 'task_1');
  assert.deepEqual(calls, ['createTask', 'start', 'comment', 'complete']);
  assert.equal(server.topics('task_1').length, 1, 'the next task has an agent run');
});

test('a lost create response is recovered by name, not duplicated', () => {
  const server = fixture();
  // The server creates the task but the client never receives the response.
  const created = server.createTask(next);
  assert.equal(server.findTaskByName(next.name).id, created.id);
  const result = advance(server);
  assert.equal(result.task.id, created.id, 'reuses the task the server already made');
  // Only the next task exists beyond the seeded caller: nothing was duplicated.
  assert.deepEqual(Object.keys(server.state.tasks).filter((id) => id !== 'task_caller'), [created.id]);
});

test('a task left running with no agent run is dispatched by the rerun', () => {
  const server = fixture();
  const created = server.createTask(next);
  // Mirrors the real CLI: `start` flipped the status, then the run trigger failed.
  server.state.tasks[created.id].status = 'running';
  const result = advance(server);
  assert.equal(server.topics(created.id).length, 1, 'the rerun triggered the agent run');
  assert.equal(result.dispatched, true);
});

test('a next task that never gets an agent run is an error, not a silent success', () => {
  const server = fixture();
  server.trigger = () => {}; // the trigger never produces a run
  assert.throws(() => advance(server), /no agent run; dispatch did not happen/);
});

test('a caller already completed by a lost response is not completed twice', () => {
  const server = fixture();
  let completes = 0;
  server.complete = () => { completes += 1; };
  server.settle('task_caller');
  advance(server);
  assert.equal(completes, 0, 'an already-completed caller is left alone');
});

test('the planner dispatch has no caller to close', () => {
  const server = fixture();
  const comments = [];
  server.comment = (id) => comments.push(id);
  const result = make(server, null).advance({ key: 'k', next, comment: 'c', register: () => {}, closeCaller: false });
  assert.equal(result.task.id, 'task_1');
  assert.deepEqual(comments, []);
});

test('a subtask is refused as the next task', () => {
  const server = fixture();
  const created = server.createTask(next);
  server.state.tasks[created.id].parent = { id: 'task_parent' };
  assert.throws(() => advance(server), /subtask/);
});

test('a finished next task is never restarted', () => {
  const server = fixture();
  const created = server.createTask(next);
  server.settle(created.id);
  assert.throws(() => advance(server), /already completed; refusing to restart/);
});

test('a handoff cannot be resumed by a different caller', () => {
  const server = fixture();
  advance(server);
  assert.throws(() => advance(server, { currentTaskId: 'task_other' }), /belongs to task_caller/);
});

test('a handoff cannot change its next-task inputs', () => {
  const server = fixture();
  advance(server);
  assert.throws(() => make(server).advance({ key: 'F-001:a1:evaluate:h', next: { ...next, instruction: 'different' }, comment: 'c', register: () => {} }), /different next-task inputs/);
});

test('a corrupt ledger stops the run instead of risking a duplicate', () => {
  const server = fixture();
  fs.writeFileSync(path.join(server.dir, 'handoffs.json'), '{not json');
  assert.throws(() => advance(server), /unreadable/);
});
