import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { createLh } from '../bin/handoff.mjs';

/** A paging-aware in-memory task list, mirroring `lh task list --json --root -L N --offset M`. */
function pagedServer(total, { named, pageSizeSupported = true } = {}) {
  const tasks = Array.from({ length: total }, (_, index) => ({ id: `task_${index + 1}`, identifier: `T-${index + 1}`, name: `name-${index + 1}`, parentTaskId: null }));
  if (named) tasks.push({ id: 'task_named', identifier: 'T-named', name: named, parentTaskId: null });
  const calls = [];
  const runner = (args) => {
    calls.push(args);
    const limit = Number(args[args.indexOf('-L') + 1]);
    const offset = Number(args[args.indexOf('--offset') + 1]);
    const rootOnly = args.includes('--root');
    const visible = tasks.filter((task) => !rootOnly || !task.parentTaskId);
    return { status: 0, stdout: JSON.stringify(visible.slice(offset, offset + limit)) };
  };
  return { calls, lh: createLh({ cwd: os.tmpdir(), runner }) };
}

test('finds a task by name beyond the first page instead of duplicating it', () => {
  // 250 existing tasks: the target sits past several default-sized pages.
  const server = pagedServer(250, { named: 'F-001 · evaluate · a1' });
  const found = server.lh.findTaskByName('F-001 · evaluate · a1');
  assert.equal(found?.id, 'task_named');
  assert.ok(server.calls.length >= 3, `paged through ${server.calls.length} pages`);
});

test('returns null when no task owns the name, having read every page', () => {
  const server = pagedServer(150);
  assert.equal(server.lh.findTaskByName('F-001 · evaluate · a1'), null);
  // 150 tasks at 100 per page: a full page, a short page, then an empty one.
  // A short page is not the end (a server may cap below the requested size),
  // so the lookup continues until a page comes back empty.
  assert.equal(server.calls.length, 3, 'stops only on an empty page');
});

test('a subtask is never matched by name, only top-level tasks are', () => {
  // Assert the outcome rather than the flag: passing `--root` is an
  // implementation detail, and asserting it would test the code against itself.
  // What matters is that a subtask sharing the wanted name is not returned.
  const tasks = Array.from({ length: 5 }, (_, i) => ({ id: `task_${i + 1}`, identifier: `T-${i + 1}`, name: `n${i + 1}`, parentTaskId: null }));
  tasks.push({ id: 'task_sub', identifier: 'T-sub', name: 'wanted', parentTaskId: 'task_1' });
  tasks.push({ id: 'task_root', identifier: 'T-root', name: 'wanted-too', parentTaskId: null });
  const runner = (args) => {
    const limit = Number(args[args.indexOf('-L') + 1]);
    const offset = Number(args[args.indexOf('--offset') + 1]);
    const visible = args.includes('--root') ? tasks.filter((x) => !x.parentTaskId) : tasks;
    return { status: 0, stdout: JSON.stringify(visible.slice(offset, offset + limit)) };
  };
  const lh = createLh({ cwd: os.tmpdir(), runner });
  assert.equal(lh.findTaskByName('wanted'), null, 'a subtask is invisible to the lookup');
  assert.equal(lh.findTaskByName('wanted-too')?.id, 'task_root', 'a top-level task is found');
});

test('a task view reports the parent object the real CLI returns', () => {
  const runner = () => ({ status: 0, stdout: JSON.stringify({ id: 'task_1', status: 'running', parent: { id: 'task_p', identifier: 'T-0' } }) });
  const lh = createLh({ cwd: os.tmpdir(), runner });
  const view = lh.view('task_1');
  assert.equal(view.parent.id, 'task_p');
});

/** A server that caps the page below the requested size, as a stricter deployment might. */
function cappedServer(total, { cap = 50, named } = {}) {
  const tasks = Array.from({ length: total }, (_, index) => ({ id: `task_${index + 1}`, identifier: `T-${index + 1}`, name: `name-${index + 1}`, parentTaskId: null }));
  if (named) tasks.push({ id: 'task_named', identifier: 'T-named', name: named, parentTaskId: null });
  const calls = [];
  const runner = (args) => {
    calls.push(args);
    const requested = Number(args[args.indexOf('-L') + 1]);
    const offset = Number(args[args.indexOf('--offset') + 1]);
    const limit = Math.min(requested, cap); // the server silently clamps
    return { status: 0, stdout: JSON.stringify(tasks.slice(offset, offset + limit)) };
  };
  return { calls, lh: createLh({ cwd: os.tmpdir(), runner }) };
}

test('a server that caps pages below the requested size is still read to the end', () => {
  // The client asks for 100; the server returns 50. Stopping on a short page would
  // miss the target and duplicate it.
  const server = cappedServer(251, { cap: 50, named: 'F-001 · evaluate · a1' });
  const found = server.lh.findTaskByName('F-001 · evaluate · a1');
  assert.equal(found?.id, 'task_named', 'found the task past several capped pages');
  assert.ok(server.calls.length >= 6, `kept paging (${server.calls.length} calls)`);
});

test('a server that ignores --offset cannot make the lookup loop forever', () => {
  // Always returns the same first page: the client must notice no new ids arrived.
  const tasks = Array.from({ length: 10 }, (_, i) => ({ id: `task_${i + 1}`, name: `n${i}` }));
  let calls = 0;
  const runner = () => { calls++; return { status: 0, stdout: JSON.stringify(tasks) }; };
  const lh = createLh({ cwd: os.tmpdir(), runner });
  assert.equal(lh.findTaskByName('absent'), null);
  assert.ok(calls <= 3, `stopped after ${calls} identical pages`);
});
