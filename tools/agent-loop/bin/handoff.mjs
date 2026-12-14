import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';

export class LoopError extends Error {
  constructor(message, code = 2, details) {
    super(message);
    this.code = code;
    this.details = details;
  }
}

/**
 * LobeHub transport. Every call has a timeout, and a non-zero exit is an error.
 * State is never inferred from "the call returned": callers verify against the
 * server afterwards, because a response can be lost after the server acted.
 */
export function createLh({ env = process.env, cwd, runner, timeoutMs = 60_000 }) {
  const bin = env.LOOP_LH || 'lh';
  const call = (args) => {
    if (runner) return runner(args);
    return spawnSync(bin, args, { cwd, encoding: 'utf8', env, timeout: timeoutMs });
  };
  /** A readable name for a call: the command words up to the first flag or id. */
  const label = (args) => {
    const words = [];
    for (const arg of args) {
      if (arg.startsWith('-')) break;
      if (/^(task_|tpc_|agt_|op_|[A-Z][A-Z0-9]*-\d+)$/.test(arg)) break;
      words.push(arg);
      if (words.length >= 3) break;
    }
    return words.join(' ');
  };
  const run = (args) => {
    const result = call(args);
    if (result.error) throw new LoopError(`lh ${label(args)} failed: ${result.error.message}`, 4);
    if (result.status !== 0) {
      // Name the real subcommand, never a neighbouring one, and keep stderr/stdout.
      throw new LoopError(`lh ${label(args)} failed: ${(result.stderr || result.stdout || '').trim()}`, 4);
    }
    return result.stdout || '';
  };
  const json = (args) => {
    const text = run(args);
    try { return JSON.parse(text); } catch { throw new LoopError(`lh ${label(args)} returned invalid JSON`, 4); }
  };
  /**
   * Every task, across pages. `lh task list` rejects a `limit` above 500, so the
   * page size must stay at or under that cap. A name lookup that stopped at page
   * one would miss a task and create a duplicate.
   *
   * The loop advances by the number of items the server actually returned and
   * stops only on an empty page. It must not treat a short page as the end: a
   * server may cap the page below the requested size, and stopping early there
   * would hide every task on the following pages.
   */
  const listTasks = (pageSize = 100, { maxPages = 200 } = {}) => {
    if (pageSize > 500) throw new LoopError('task list page size must not exceed 500', 4);
    const all = [];
    const seen = new Set();
    for (let page = 0; page < maxPages; page++) {
      // --root: loop tasks are always top-level, so subtasks never match by name.
      const value = json(['task', 'list', '--json', '--root', '-L', String(pageSize), '--offset', String(all.length)]);
      const items = Array.isArray(value) ? value : value.items || value.tasks || value.data;
      if (!Array.isArray(items) || items.length === 0) break;
      // A server that ignores --offset would return the same page forever.
      const fresh = items.filter((item) => item?.id && !seen.has(item.id));
      if (fresh.length === 0) break;
      for (const item of fresh) seen.add(item.id);
      all.push(...fresh);
    }
    return all;
  };
  return {
    createTask: (input) => {
      const args = ['task', 'create', '-n', input.name, '-i', input.instruction, '--agent', input.agentId, '--json'];
      if (input.originAgent && input.originTopic) args.push('--origin-agent', input.originAgent, '--origin-topic', input.originTopic);
      const created = json(args);
      const task = created.task || created;
      if (!task.id) throw new LoopError('lh task create returned no task id', 4);
      return { id: task.id, identifier: task.identifier };
    },
    /** Find the task a deterministic name already owns. */
    findTaskByName: (name) => {
      const found = listTasks().find((item) => item.name === name);
      return found ? { id: found.id, identifier: found.identifier } : null;
    },
    view: (id) => json(['task', 'view', id, '--json']),
    topics: (id) => {
      const value = json(['task', 'topic', 'list', id, '--json']);
      return Array.isArray(value) ? value : value.items || value.topics || value.data || [];
    },
    start: (id) => run(['task', 'start', id, '--json']),
    /** Trigger execution without touching status; does not return early on `running`. */
    trigger: (id) => run(['task', 'run', id, '--json']),
    comment: (id, message) => run(['task', 'comment', id, '-m', message]),
    complete: (id) => run(['task', 'complete', id]),
    notify: (input) => run(['notify', '--topic', input.topicId, '--agent-id', input.agentId, '-c', input.content, '--json']),
  };
}

const TERMINAL = new Set(['completed', 'failed', 'canceled']);

/**
 * One durable handoff: create → start → comment on caller → request caller completion.
 *
 * Each step is verified against LobeHub before it is considered done, so a lost
 * response is repaired by the next invocation instead of duplicated. Nothing is
 * written after an effect without also being recoverable from server state.
 */
export function createHandoff({ statePath, lh, env = process.env }) {
  const load = () => {
    try {
      const parsed = JSON.parse(fs.readFileSync(statePath, 'utf8'));
      return parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : {};
    } catch (error) {
      if (error.code === 'ENOENT') return {};
      // A corrupt ledger must stop the run: treating it as empty would create duplicates.
      throw new LoopError(`handoff ledger ${statePath} is unreadable (${error.message}); repair or remove it before rerunning`, 4);
    }
  };
  const save = (state) => {
    fs.mkdirSync(path.dirname(statePath), { recursive: true });
    const tmp = `${statePath}.${process.pid}.tmp`;
    fs.writeFileSync(tmp, `${JSON.stringify(state, null, 2)}\n`);
    fs.renameSync(tmp, statePath);
  };
  const isTopLevel = (task) => {
    // `lh task view` reports a `parent` object (or null); older list output uses `parentTaskId`.
    const parent = task.parent ?? task.parentTaskId;
    if (parent && (typeof parent !== 'object' || Object.keys(parent).length)) return false;
    return true;
  };

  /**
   * Advance one handoff.
   * `closeCaller: false` is for the planner's initial dispatch, which has no
   * calling task to comment on or complete.
   */
  function advance({ key, currentTaskId, next, comment, register, closeCaller = true }) {
    const caller = currentTaskId || env.LOBEHUB_TASK_ID;
    if (closeCaller && !caller) throw new LoopError('LOBEHUB_TASK_ID is required; end commands must run inside their task.');
    const state = load();
    const item = state[key] || { currentTaskId: caller || null, next };
    if (closeCaller && item.currentTaskId !== caller) throw new LoopError(`Handoff ${key} belongs to ${item.currentTaskId}, not ${caller}.`);
    if (JSON.stringify(item.next) !== JSON.stringify(next)) throw new LoopError(`Handoff ${key} already holds different next-task inputs.`);

    // 1. Resolve the next task. The deterministic name is the idempotency key:
    // a lost create response is recovered by finding the task by name.
    if (!item.task) {
      const existing = lh.findTaskByName(next.name);
      if (existing) {
        item.task = existing;
        item.recovered = 'found-by-name';
      } else {
        item.task = lh.createTask(next);
      }
      item.createdAt = item.createdAt || new Date().toISOString();
      state[key] = item;
      save(state);
    }
    const taskId = item.task.id;

    // The next task's identity must be in the ledger before it can run.
    if (register) register(item.task);

    // 2. The next task must be healthy on EVERY invocation, not only the first.
    //    An agent can fail or be cancelled after it was dispatched; a handoff
    //    that only checked once would complete the caller and leave the feature
    //    waiting on a dead task.
    const view = lh.view(taskId);
    if (!isTopLevel(view)) throw new LoopError(`Task ${taskId} is a subtask; end commands require top-level tasks.`);
    if (view.status === 'failed' || view.status === 'canceled') {
      // Never silently restart a task that died: that would spend an agent run
      // nobody asked for. The failure is surfaced so the planner can decide.
      throw new LoopError(`Next task ${taskId} is ${view.status}${view.error ? `: ${view.error}` : ''}. It was dispatched but did not finish; planner intervention required.`, 4);
    }

    // `running` is not proof of dispatch: LobeHub sets it before triggering the
    // agent. A task topic carrying an operationId is.
    //
    // A task that WAS dispatched can stop later: its run ends without the end
    // command, and LobeHub leaves it `paused`. Rerunning the command must resume
    // it, or the handoff would report success while nothing is running.
    const stopped = ['paused', 'backlog', 'scheduled'].includes(view.status);
    const runs = () => lh.topics(taskId).filter((topic) => topic.operationId).length;
    // `resumeFrom` is a durable intent: the run count before a resume was started.
    // A crash between `start` (which flips the status) and the run it triggers
    // leaves `running` with only the OLD run; without this the next rerun would
    // treat the task as dispatched and close the caller over work nobody runs.
    const resuming = item.resumeFrom !== undefined;
    if (!item.dispatched || stopped || resuming) {
      if (TERMINAL.has(view.status)) throw new LoopError(`Next task ${taskId} is already ${view.status}; refusing to restart it.`, 4);
      // Use the persisted count when resuming. The crash may have landed AFTER
      // the run was triggered, so recomputing here would trigger a second run.
      const before = resuming ? item.resumeFrom : runs();
      if (!resuming) {
        item.resumeFrom = before;
        state[key] = item;
        save(state);
      }
      if (stopped) lh.start(taskId); // backlog/paused → running (and triggers the run)
      if (runs() === before) lh.trigger(taskId); // already running: start returned early
      if (runs() <= before && item.dispatched) {
        throw new LoopError(`Next task ${taskId} did not start a new agent run; dispatch did not happen. Rerun this command.`, 4);
      }
      if (runs() === 0) throw new LoopError(`Next task ${taskId} has no agent run; dispatch did not happen. Rerun this command.`, 4);
      if (item.dispatched) item.resumedAt = new Date().toISOString();
      delete item.resumeFrom;
      item.dispatched = true;
      item.dispatchedAt = item.dispatchedAt || new Date().toISOString();
      state[key] = item;
      save(state);
    }

    // 3. Bookkeeping on the calling task. Skipped for the planner's initial dispatch.
    if (!closeCaller) return item;
    if (!item.commented) {
      const callerView = lh.view(caller);
      if (!TERMINAL.has(callerView.status)) {
        lh.comment(caller, comment);
        item.commented = true;
        state[key] = item;
        save(state);
      } else {
        item.commented = true;
        state[key] = item;
        save(state);
      }
    }
    if (!item.completionRequested) {
      const status = lh.view(caller).status;
      if (!TERMINAL.has(status)) lh.complete(caller);
      item.completionRequested = true;
      item.completedAt = item.completedAt || new Date().toISOString();
      state[key] = item;
      save(state);
    }
    return item;
  }
  return { advance, load };
}
