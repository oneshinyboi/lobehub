import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { createHandoff, createLh, LoopError } from './handoff.mjs';

const CWD = process.cwd();
const fail = (message, code = 2, details) => { throw new LoopError(message, code, details); };

function mainRoot() {
  if (process.env.LOOP_ROOT) return path.resolve(process.env.LOOP_ROOT);
  const common = spawnSync('git', ['rev-parse', '--path-format=absolute', '--git-common-dir'], { cwd: CWD, encoding: 'utf8' });
  if (common.status === 0) {
    const dir = path.resolve(CWD, common.stdout.trim());
    if (path.basename(dir) === '.git') return path.dirname(dir);
  }
  const top = spawnSync('git', ['rev-parse', '--show-toplevel'], { cwd: CWD, encoding: 'utf8' });
  return top.status === 0 ? top.stdout.trim() : CWD;
}
const ROOT = mainRoot();
const DIR = path.join(ROOT, '.loop');
const paths = {
  config: path.join(DIR, 'config.json'),
  features: path.join(DIR, 'features.json'),
  tasks: path.join(DIR, 'tasks.json'),
  handoffs: path.join(DIR, 'handoffs.json'),
  locks: path.join(DIR, 'locks'),
};
const TERMINAL = new Set(['completed', 'failed', 'canceled']);
// Attempts in these states are over: a rerun must never resume them.
// `retrying` is transient: a failed attempt hands over to the next one and is
// then finished, so it must never be re-dispatched.
// `contract_defect` is finished too, so a revised contract starts a new attempt.
const FINISHED = new Set(['landed', 'exhausted', 'error', 'retrying', 'contract_defect', 'superseded']);
/** Attempts that are waiting on an agent right now. */
const LIVE = new Set(['implementing', 'verifying', 'reverifying']);
/**
 * How many bounded implementation attempts a feature has spent.
 *
 * The count is a durable record, written once when an implementer is actually
 * dispatched for an attempt, and it is never refunded: an attempt that really
 * ran stays spent even if it later ends in `error` (a moved base, a verifier that
 * could not run). Deriving this from mutable attempt state let a later error
 * hand budget back, so more than `maxAttempts` implementers could run.
 *
 * A contract defect costs nothing, because it is the contract's fault and its
 * attempt is superseded. An infrastructure error costs nothing only if no
 * implementer ran for it; one that ran and then hit a moved base is still a
 * real attempt.
 */
const spentAttempts = (f) => (f.attempts || []).filter((item) => item.implementerDispatched === true).length;
/** Mark an attempt as having consumed budget. Idempotent. */
const markSpent = (attempt) => { attempt.implementerDispatched = true; };
/**
 * Return an attempt's budget. Used only for a CONTRACT_DEFECT: the implementer
 * did run, but it was defeated by the contract rather than by its own work, so
 * the attempt is not held against the feature. This is an explicit decision
 * recorded at the moment the defect is found — never an inference from a later
 * state, which is what previously let an ordinary error hand budget back.
 */
const refundAttempt = (attempt) => { attempt.implementerDispatched = false; attempt.budgetRefunded = 'contract_defect'; };

const json = (file, fallback) => { try { return JSON.parse(fs.readFileSync(file, 'utf8')); } catch { return fallback; } };
const save = (file, value) => {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const tmp = `${file}.${process.pid}.tmp`;
  fs.writeFileSync(tmp, `${JSON.stringify(value, null, 2)}\n`);
  fs.renameSync(tmp, file);
};
const config = () => json(paths.config, {});
const features = () => json(paths.features, { features: [] });
const featureOf = (state, id) => state.features.find((item) => item.id === id) || fail(`unknown feature ${id}`);
const contractPath = (id) => path.join(DIR, 'contracts', `${id}.json`);
const contractOf = (id) => json(contractPath(id), null) || fail(`no contract for ${id}`);
const hash = (value) => crypto.createHash('sha256').update(JSON.stringify(value)).digest('hex');
const git = (args, cwd = ROOT, allowFailure = false) => {
  const result = spawnSync('git', args, { cwd, encoding: 'utf8', timeout: 120_000 });
  if (result.error) fail(`git ${args[0]} failed: ${result.error.message}`, 4);
  if (result.status !== 0 && !allowFailure) fail(`git ${args.join(' ')} failed: ${(result.stderr || '').trim()}`, 4);
  return { status: result.status, stdout: (result.stdout || '').trim(), stderr: (result.stderr || '').trim() };
};
const lh = createLh({ cwd: ROOT });
const rel = (file) => path.relative(ROOT, file).split(path.sep).join('/');
const currentTask = () => process.env.LOBEHUB_TASK_ID || fail('LOBEHUB_TASK_ID is required; end commands must run inside their task.');
const requireLobe = () => {
  const cfg = config();
  if (!cfg.lobe?.enabled) fail('LobeHub integration is disabled in .loop/config.json.', 4);
  return cfg;
};
const maxAttempts = (cfg) => cfg.maxAttempts || 2;
/**
 * The budget for one feature: the configured cap plus whatever the planner has
 * granted it. The budget exists so a loop cannot spin on its own; an extension is
 * a deliberate decision, recorded on the feature with a reason.
 */
const effectiveMaxAttempts = (cfg, f) => maxAttempts(cfg) + (f?.extraAttempts || 0);
/**
 * How many verification rounds one attempt may have, including the first.
 *
 * A verifier that cannot run has not judged the candidate, so re-running the same
 * SHA is the right response — but only a bounded number of times, or a broken
 * machine would loop forever. `1` restores the old behaviour (first error is
 * terminal); `2` allows one re-verification.
 */
const maxVerifications = (cfg) => {
  const value = Number(cfg.maxVerifications);
  return Number.isFinite(value) && value >= 1 ? Math.floor(value) : 2;
};
/** The verification round a given evaluator task belongs to (default: the first). */
const roundOfTask = (attempt, taskId) => (attempt.verifications || []).find((item) => item.taskId === taskId)?.round ?? 1;
/** The round of the attempt's CURRENT evaluator task. */
const currentRound = (attempt) => roundOfTask(attempt, attempt.evaluatorTaskId);
const ancestor = (base, head) => git(['merge-base', '--is-ancestor', base, head], ROOT, true).status === 0;
const attemptOf = (f, number) => (f.attempts || []).find((item) => item.number === number);
/**
 * Task names are the idempotency key, so they must identify the repository too.
 * Two repositories sharing one LobeHub workspace both have an `F-001`; without a
 * scope, by-name recovery would hand one repository the other's task. The scope
 * is the configured project plus a short hash of the repository path, which is
 * unique per checkout even when two projects share a name.
 */
const repoScope = () => {
  const project = String(config().project || path.basename(ROOT)).replace(/[^\w.-]+/g, '-').slice(0, 40) || 'loop';
  return `${project}-${crypto.createHash('sha256').update(ROOT).digest('hex').slice(0, 8)}`;
};
const attemptName = (f, number) => `${repoScope()} / ${f.id} · implement · a${number}`;
/**
 * A verification round keeps its own task, so its name must be unique too. The
 * first round keeps the original name, so existing ledgers, running tasks and
 * by-name recovery are unchanged; later rounds add `· rN`.
 */
const evaluationName = (f, number, round = 1) => `${repoScope()} / ${f.id} · evaluate · a${number}${round > 1 ? ` · r${round}` : ''}`;
/**
 * A handoff key names one dispatch: feature, attempt, role and the contract it was
 * dispatched under. Including the contract hash means a revised contract always
 * gets a fresh handoff instead of colliding with the previous instructions, and
 * including the round keeps each re-verification of one attempt separate.
 */
const handoffKey = (f, number, role, contractHash, round = 1) => `${f.id}:a${number}:${role}:${String(contractHash).slice(0, 12)}${round > 1 ? `:r${round}` : ''}`;
/** The receipt for one verification round. Round 1 keeps the original name. */
const receiptFile = (attempt, sha, round = 1) => path.join(DIR, 'evaluations', `${attempt.id}${round > 1 ? `-r${round}` : ''}-${sha.slice(0, 12)}.json`);
const plannerOrigin = (cfg) => (cfg.lobe?.originAgent && cfg.lobe?.originTopic ? { agentId: cfg.lobe.originAgent, topicId: cfg.lobe.originTopic } : null);

/**
 * The ledger holds every feature, so every transition resolves the feature by id
 * at the moment of writing. Nothing keeps a stale in-memory copy across an effect.
 */
function update(featureId, mutate) {
  const state = features();
  const f = featureOf(state, featureId);
  mutate(f, state);
  save(paths.features, state);
  return f;
}

// ── attempts ──────────────────────────────────────────────────────────────────

/** Provision an attempt's branch and worktree exactly once, and record it. */
function ensureAttempt(f, number, base, contractHash) {
  const existing = attemptOf(f, number);
  if (existing) {
    if (existing.base !== base || existing.contractHash !== contractHash) {
      fail(`attempt ${f.id}-a${number} already exists with a different base or contract`, 4);
    }
    return existing;
  }
  const branch = `feature/${f.id}-a${number}`;
  const worktree = path.join(DIR, 'worktrees', `${f.id}-a${number}`);
  const branchExists = git(['show-ref', '--verify', '--quiet', `refs/heads/${branch}`], ROOT, true).status === 0;
  const dirExists = fs.existsSync(worktree);
  if (branchExists || dirExists) {
    // No ledger record, but the branch or worktree is present: adopt it only if pristine.
    const clean = dirExists && !git(['status', '--porcelain'], worktree, true).stdout;
    const head = dirExists ? git(['rev-parse', 'HEAD'], worktree, true).stdout : git(['rev-parse', branch], ROOT, true).stdout;
    if (!clean || head !== base) fail(`attempt ${f.id}-a${number} has a non-pristine worktree or branch; remove it deliberately`, 4);
    // Clean at the right commit is not enough: the worktree must be on the attempt's
    // branch. Adopting one on another branch only failed later, at `submit`.
    if (dirExists) {
      const on = git(['rev-parse', '--abbrev-ref', 'HEAD'], worktree, true).stdout;
      if (on !== branch) fail(`attempt ${f.id}-a${number} has a worktree on ${on || 'an unknown branch'}, expected ${branch}; remove it deliberately`, 4);
    }
  } else {
    git(['worktree', 'add', '-b', branch, worktree, base]);
  }
  const attempt = { id: `${f.id}-a${number}`, number, base, branch, worktree, contractHash, state: 'implementing', createdAt: new Date().toISOString() };
  f.attempts = [...(f.attempts || []), attempt];
  return attempt;
}

// ── instructions ──────────────────────────────────────────────────────────────

function instruction({ f, c, attempt, role, base, sha, repairNotes, loopCommand, round = 1, cap = 2 }) {
  const cwd = role === 'implement' ? attempt.worktree : ROOT;
  const command = `lh whoami >/dev/null 2>&1 && cd ${JSON.stringify(cwd)} && node ${JSON.stringify(loopCommand)}`;
  const end = role === 'implement'
    ? `${command} submit --feature ${f.id} --base ${base} --head <candidate-sha>`
    : `${command} verdict --feature ${f.id} --sha ${sha} --result pass|fail|contract_defect|error --summary "Short explanation"`;
  const common = [`Contract: ${contractPath(f.id)}`, `Base SHA: ${base}`, `Branch: ${attempt.branch}`, `Contract hash: ${c.hash}`];
  if (role === 'implement') {
    return [
      `# ${f.id} · implement · a${attempt.number}`, '', c.description || '', '',
      `Work only in: ${attempt.worktree}`, ...common, '',
      'Implement only this feature. Commit every product change. Do not merge or change the base.',
      'Run the contract acceptance commands before submitting, but do not treat your own run as the verdict.', '',
      repairNotes ? `## Repair brief\n${repairNotes}\n` : '',
      '## Required end command', 'Run this command exactly as written; it changes to the worktree itself:', '```sh', end, '```',
      'If it rejects the candidate, fix the specific feedback and rerun the same command.',
      'Do not call `lh task complete` yourself. A successful submit starts the evaluator and requests completion of this task.',
    ].join('\n');
  }
  return [
    `# ${f.id} · evaluate · a${attempt.number}${round > 1 ? ` · r${round}` : ''}`, '', `Candidate SHA: ${sha}`, ...common,
    `Verification round: ${round} of ${cap}`, '',
    `Repository: ${ROOT}`, '',
    'Evaluate only this exact candidate. Never edit the implementation.',
    'Inspect the diff for semantic defects, disabled checks/auth and unrelated changes.',
    c.acceptance?.manual?.length ? `Manual/product checks required:\n${c.acceptance.manual.map((x) => `- ${x}`).join('\n')}` : 'No manual product checks are declared.',
    'The end command independently reruns every acceptance command. A claimed pass cannot override a failed command.', '',
    '## Required end command', 'Run this command exactly as written; it changes to the repository root:', '```sh', end, '```',
    'Use `--notes <file>` for a detailed repair brief or product-check observations.',
    'PASS lands this SHA. FAIL starts one fresh implementation attempt while budget remains.',
    'CONTRACT_DEFECT returns the attempt to the planner; the contract needs revising.',
    `ERROR means the verifier could not run. The same candidate is then re-verified in a new evaluator task, up to ${cap} round${cap === 1 ? '' : 's'}. Use ERROR only for an environment or verifier failure, never for a candidate you believe is wrong.`,
    'Do not call `lh task complete` yourself. The successful verdict command does that after recording the outcome.',
  ].join('\n');
}
function nextInput({ cfg, f, c, attempt, role, base, sha, repairNotes, loopCommand, round = 1 }) {
  return {
    name: role === 'implement' ? attemptName(f, attempt.number) : evaluationName(f, attempt.number, round),
    agentId: role === 'implement' ? cfg.agents.implementer : cfg.agents.evaluator,
    instruction: instruction({ f, c, attempt, role, base, sha, repairNotes, loopCommand, round, cap: maxVerifications(cfg) }),
  };
}

// ── task dispatch ─────────────────────────────────────────────────────────────

/** Record the next task's identity in the ledger before that task can run. */
function registerTask(featureId, number, role, task, round = 1) {
  update(featureId, (f) => {
    const attempt = attemptOf(f, number);
    if (!attempt) fail(`attempt a${number} is missing before task registration`, 4);
    if (role === 'implement') {
      if (attempt.implementTaskId && attempt.implementTaskId !== task.id) fail(`attempt a${number} already has a different implement task (${attempt.implementTaskId})`, 4);
      attempt.implementTaskId = task.id;
      attempt.implementTaskIdentifier = task.identifier;
      return;
    }
    // Evaluation: one task per verification round. `evaluatorTaskId` is always the
    // CURRENT round's task, and every round is kept in `verifications` so a
    // superseded round's task can still be recognised and told not to act.
    const rounds = attempt.verifications || (attempt.verifications = []);
    const existing = rounds.find((item) => item.round === round);
    if (existing && existing.taskId !== task.id) fail(`attempt a${number} verification round ${round} already has a different task (${existing.taskId})`, 4);
    if (!existing) rounds.push({ round, taskId: task.id, taskIdentifier: task.identifier, sha: attempt.head || null, at: new Date().toISOString() });
    attempt.evaluatorTaskId = task.id;
    attempt.evaluatorTaskIdentifier = task.identifier;
    attempt.verificationRound = round;
  });
  const tasks = json(paths.tasks, {});
  const state = features();
  const attempt = attemptOf(featureOf(state, featureId), number);
  tasks[attempt.id] = { ...(tasks[attempt.id] || {}), [role === 'implement' ? 'implementTaskId' : 'evaluatorTaskId']: task.id };
  save(paths.tasks, tasks);
}

/** Dispatch one top-level task through the durable handoff. Safe to rerun. */
function dispatch({ cfg, f, c, attempt, role, base, sha, repairNotes, loopCommand, key, comment, closeCaller = true, round = 1 }) {
  const next = nextInput({ cfg, f, c, attempt, role, base, sha, repairNotes: repairNotes || '', loopCommand, round });
  if (!next.agentId) fail(`no agents.${role === 'implement' ? 'implementer' : 'evaluator'} in config`, 4);
  const result = createHandoff({ statePath: paths.handoffs, lh }).advance({
    key,
    // The planner's initial dispatch runs outside any task and has no caller to close.
    currentTaskId: closeCaller ? currentTask() : null,
    next,
    comment,
    closeCaller,
    register: (task) => registerTask(f.id, attempt.number, role, task, round),
  });
  return result;
}

/** The planner's entry point: provision and start attempt N. Resumable. */
function taskCreateUnlocked(pos, flags, loopCommand) {
  const id = pos[0];
  if (!id) fail('usage: loop task create <id> [--run]');
  const cfg = requireLobe();
  const initial = features();
  const f = featureOf(initial, id);
  if (f.passes) fail(`${id} has already landed`, 4);
  if (f.state === 'blocked') fail(`${id} is blocked (${f.blockedReason || 'no reason recorded'}); unblock it before dispatching`, 4);
  const c = contractOf(id);
  const contractHash = hash(c);
  if (f.contractHash && f.contractHash !== contractHash) fail(`contract changed after dispatch: expected ${f.contractHash}, found ${contractHash}`);
  // A contract defect is only recoverable by accepting a revision. Without that,
  // the stored hash still matches the unchanged contract and a new attempt would
  // silently start on the contract the evaluator just rejected.
  const unresolvedDefect = (f.attempts || []).some((item) => item.state === 'contract_defect');
  if (unresolvedDefect) fail(`${id} has an unresolved contract defect; revise the contract and run \`loop contract accept ${id}\` first`, 4);

  const live = (f.attempts || []).filter((item) => LIVE.has(item.state));
  if (live.length > 1) fail(`${id} has ${live.length} live attempts; only one may be in flight`, 4);
  let number = live[0]?.number;

  if (number) {
    // A live attempt whose LobeHub task no longer exists cannot be resumed, and
    // an opaque `lh task view … missing` failure would leave the feature wedged
    // forever. Say what happened and how to recover.
    const liveAttempt = live[0];
    if (liveAttempt.implementTaskId || liveAttempt.evaluatorTaskId) {
      const taskId = liveAttempt.evaluatorTaskId || liveAttempt.implementTaskId;
      let missing = false;
      try { lh.view(taskId); } catch { missing = true; }
      if (missing) {
        fail(`${id} a${number} is ${liveAttempt.state}, but its LobeHub task ${taskId} no longer exists, so it cannot be resumed. No command can repair this automatically: decide whether the work is still wanted, then set that attempt's state to \`error\` in .loop/features.json and run \`loop task create ${id} --run\` to dispatch a fresh attempt.`, 4);
      }
    }
    if (liveAttempt.state === 'reverifying') {
      // A re-verification was recorded but its evaluator may never have started.
      // Finish that handoff instead of dispatching an implementer over it.
      // The planner runs outside any task, so there is no caller to comment on or
      // complete; asking for one made this recovery impossible (no LOBEHUB_TASK_ID).
      resumeReverify({ cfg, f: featureOf(features(), id), c: { ...c, hash: contractHash }, attempt: liveAttempt, loopCommand, closeCaller: false });
      console.log(`resumed verification for ${attemptName(f, number)} (round ${liveAttempt.outcome?.to ?? '?'})`);
      return;
    }
  }

  if (!number) {
    // The budget counts attempts an implementer was really dispatched for.
    if (spentAttempts(f) >= effectiveMaxAttempts(cfg, f)) fail(`${id} exhausted its ${effectiveMaxAttempts(cfg, f)} attempts; run \`loop feature extend ${id} --by 1 --reason "..."\` to grant more`, 4);
    const base = git(['rev-parse', cfg.baseBranch]).stdout;
    if (!ancestor(c.base, base)) fail(`${cfg.baseBranch} no longer contains contract base ${c.base.slice(0, 12)}`, 4);
    number = Math.max(0, ...(f.attempts || []).map((item) => item.number)) + 1;
    update(id, (state) => {
      ensureAttempt(state, number, base, contractHash);
      state.contractHash = contractHash;
      state.currentAttempt = number;
    });
  }
  const state = features();
  const attempt = attemptOf(featureOf(state, id), number);
  // Count the attempt before dispatching it. A crash after the implementer starts
  // must not leave it uncounted, which would let the budget overrun.
  update(id, (current) => { markSpent(attemptOf(current, number)); });
  // The planner runs this outside any task: there is no caller to close.
  dispatch({ cfg, f: featureOf(state, id), c: { ...c, hash: contractHash }, attempt, role: 'implement', base: attempt.base, repairNotes: attemptOf(featureOf(state, id), number - 1)?.repairNotes || '', loopCommand, key: handoffKey(f, number, 'implement', contractHash), comment: `Dispatched ${attemptName(f, number)}.`, closeCaller: false });
  // Never step a live attempt backwards: an attempt that is already `verifying`
  // has an evaluator in flight and must keep that state. The FEATURE, however,
  // always reflects its current attempt: after a verifier error the new attempt
  // is `implementing`, so the feature must not keep reading `error`.
  update(id, (current) => {
    const item = attemptOf(current, number);
    if (!LIVE.has(item.state)) item.state = 'implementing';
    current.currentAttempt = number;
    current.state = item.state;
  });
  console.log(`dispatched ${attemptName(f, number)} (attempt ${number} of ${effectiveMaxAttempts(cfg, featureOf(features(), id))})`);
  console.log(`worktree: ${attempt.worktree}`);
  console.log(`base: ${attempt.base}`);
}

// ── submit (implementer) ──────────────────────────────────────────────────────

function normalizePatterns(patterns) {
  return (patterns || []).filter(Boolean).map((value) => String(value).replaceAll('\\', '/').replace(/^\.\//, '').replace(/\/$/, ''));
}
function globRegex(pattern) {
  let source = '';
  for (let index = 0; index < pattern.length; index++) {
    const char = pattern[index];
    if (char === '*') {
      if (pattern[index + 1] === '*') {
        while (pattern[index + 1] === '*') index++;
        if (pattern[index + 1] === '/') { index++; source += '(?:.*/)?'; } else source += '.*';
      } else source += '[^/]*';
    } else if (char === '?') source += '[^/]';
    else source += char.replace(/[\\^$.*+?()[\]{}|]/g, '\\$&');
  }
  return new RegExp(`^${source}$`);
}
function matches(file, pattern) {
  const p = pattern.replaceAll('\\', '/').replace(/^\.\//, '');
  if (!p.includes('*') && !p.includes('?')) return file === p || file.startsWith(`${p}/`);
  return globRegex(p).test(file) || (!p.includes('/') && globRegex(p).test(path.basename(file)));
}
const matchesAny = (file, patterns) => normalizePatterns(patterns).some((p) => matches(file, p));
/**
 * Whether a path is a test file. Anchored so ordinary words ending in the same
 * letters are not swept in: `latest.js`, `contest.js` and `attire.spec.md` are
 * not tests, while `a.test.js`, `foo_test.py`, `test_foo.py` and anything under
 * `tests/` or `__tests__/` are.
 */
const testFile = (file) => {
  const name = file.split('/').pop();
  return (
    /(^|\/)(__tests__|tests?|specs?)(\/|$)/i.test(file) ||
    /\.(test|spec)\.[cm]?[jt]sx?$/i.test(name) ||
    /(^|[._-])test\.[cm]?[jt]sx?$/i.test(name) ||
    /(^test_[^/]*|[^/]*_test)\.py$/i.test(name) ||
    /(^|\/)conftest\.py$/i.test(file) ||
    /_test\.go$/i.test(name) ||
    /(^|\/)tests?\/[^/]*\.rs$/i.test(file) ||
    /(^|[._-])tests?\.(?:java|kt|groovy|rb)$/i.test(name)
  );
};
// xit/xdescribe/fit/fdescribe, .skip/.only/.todo (incl. it.each(...).skip), pytest markers, bare skip()/xfail().
/**
 * A newly added line that disables a test. Anchored on word boundaries so it
 * cannot fire inside an identifier. Covers the JS focused/skipped aliases, the
 * `.skip`/`.only`/`.todo` family including `it.each(...).skip`, pytest and
 * unittest decorators and calls, and bare `skip(`/`xfail(` helpers.
 */
const SKIP_DIRECTIVE = new RegExp([
  // JS aliases: xit( xtest( xdescribe( fit( fdescribe(
  '\\b(?:xit|xtest|xdescribe|fit|fdescribe)\\s*\\(',
  // it.skip / test.only / describe.todo, with an optional .each(...) before the
  // modifier. That argument list may itself contain parentheses, as in
  // it.each(makeCases(1)).skip(...), so one level of nesting is allowed.
  '\\b(?:it|test|describe|context|suite)(?:\\.each\\s*\\((?:[^()]|\\([^()]*\\))*\\))?\\s*\\.\\s*(?:skip|only|todo)\\b',
  // The same as a call, plus chained modifiers such as test.concurrent.only(
  '\\b(?:it|test|describe|context|suite)(?:\\.each\\s*\\((?:[^()]|\\([^()]*\\))*\\))?(?:\\.[a-z]+)*\\s*\\.\\s*(?:skip|only|todo)\\s*\\(',
  // pytest: @pytest.mark.skip / skipif / xfail, pytestmark =, pytest.skip(
  '@pytest\\.mark\\.(?:skip|skipif|xfail)\\b',
  '\\bpytestmark\\s*=',
  '\\bpytest\\.skip\\s*\\(',
  // unittest: @unittest.skip( @unittest.skipIf( @unittest.skipUnless( @unittest.expectedFailure
  '@unittest\\.(?:skip|skipIf|skipUnless|expectedFailure)\\b',
  // Go: t.Skip( t.Skipf( ; Rust: #[ignore]
  '\\bt\\.Skip(?:f|Now)?\\s*\\(',
  '#\\[\\s*ignore\\b',
  // bare helper calls, as a statement: skip( xfail( . Anchored to the start of
  // the line (after indentation, or a decorator-like prefix) so that a string or
  // comment containing "skip(" is not mistaken for a disabled test.
  '(?:^|\n)\\s*(?:await\\s+)?(?:self\\.|this\\.|ctx\\.)?(?:skip|xfail)\\s*\\(',
].join('|'));

function checkCandidate({ c, attempt, base, head }) {
  if (!ancestor(c.base, base)) fail(`attempt base ${base.slice(0, 12)} does not contain contract base ${c.base.slice(0, 12)}`);
  if (!ancestor(base, head)) fail(`candidate ${head.slice(0, 12)} does not descend from attempt base ${base.slice(0, 12)}`);
  if (base === head) fail('candidate contains no commits after the attempt base');
  const branch = git(['rev-parse', '--abbrev-ref', 'HEAD'], attempt.worktree).stdout;
  if (branch !== attempt.branch) fail(`candidate worktree is on ${branch}, expected ${attempt.branch}`);
  if (git(['rev-parse', 'HEAD'], attempt.worktree).stdout !== head) fail('candidate worktree HEAD is not the supplied head');
  const dirty = git(['status', '--porcelain', '-uno'], attempt.worktree, true).stdout;
  if (dirty) fail('candidate worktree has tracked changes; commit or restore them before submitting', 2, { dirty });
  const changes = git(['diff', '--name-status', '--find-renames', `${base}..${head}`]).stdout.split('\n').filter(Boolean).map((line) => {
    const [status, ...files] = line.split('\t');
    return { status: status[0], files };
  });
  const files = [...new Set(changes.flatMap((change) => change.files))];
  if (!files.length) fail('candidate diff contains no changed files');

  // .loop/ is loop control state: none of it may ride in a candidate.
  const loopFiles = files.filter((file) => file === '.loop' || file.startsWith('.loop/'));
  if (loopFiles.length) fail(`loop control state must not be changed in a candidate: ${loopFiles.join(', ')}`, 2, { files: loopFiles });
  const scopes = normalizePatterns(c.paths);
  const outside = files.filter((file) => !scopes.length || !matchesAny(file, scopes));
  if (outside.length) fail(`changed files outside contract paths: ${outside.join(', ')}`, 2, { files: outside });
  const excluded = files.filter((file) => matchesAny(file, c.outOfScope));
  if (excluded.length) fail(`changed files excluded by outOfScope: ${excluded.join(', ')}`, 2, { files: excluded });

  const policy = c.testPolicy || {};
  const allowed = normalizePatterns(policy.allowedModifications);
  const violations = [];
  for (const change of changes) {
    for (const file of change.files) {
      if (!testFile(file)) continue;
      const approved = matchesAny(file, allowed);
      if (change.status === 'A') { if (policy.newTests === 'forbidden' && !approved) violations.push(`added test ${file}`); continue; }
      if (change.status === 'D') { if (policy.delete !== 'allowed' || !approved) violations.push(`deleted test ${file}`); continue; }
      if (!approved) violations.push(`${change.status} ${file}`);
    }
  }
  if (violations.length) fail(`test policy violated (testPolicy.allowedModifications / newTests / delete): ${violations.join(', ')}`, 2, { violations });
  if ((policy.skipOrOnly || 'forbidden') === 'forbidden') {
    const skipped = [];
    for (const file of files.filter(testFile)) {
      const added = git(['diff', '--unified=0', '--no-color', `${base}..${head}`, '--', file]).stdout
        .split('\n').filter((line) => line.startsWith('+') && !line.startsWith('+++'));
      for (const line of added) if (SKIP_DIRECTIVE.test(line)) skipped.push(`${file}: ${line.slice(1).trim()}`);
    }
    if (skipped.length) fail(`new skip/only directives are forbidden: ${skipped.join('; ')}`, 2, { violations: skipped });
  }
  return { changes, files, tree: 'clean' };
}

const commitSha = (value, label) => {
  if (typeof value !== 'string' || !/^[0-9a-f]{40}$/.test(value)) fail(`${label} must be a full 40-character commit SHA`);
  const result = git(['rev-parse', '--verify', `${value}^{commit}`], ROOT, true);
  if (result.status !== 0) fail(`${label} is not a commit: ${value}`);
  return result.stdout;
};
/**
 * Resolve the attempt from the current task, so the ledger pointer is never a race.
 * Also verifies the caller is a top-level task: `lh task view` reports a `parent`
 * object (or null), so both that and the list shape's `parentTaskId` are checked.
 *
 * A caller that is already completed is normally a stale rerun and is refused.
 * The exception is recovery: if the ledger already holds the work this command
 * performs, the server completed the task while the response was lost, so the
 * rerun must be allowed to finish the remaining bookkeeping.
 */
const attemptForTask = (f, role, { allowCompleted = false } = {}) => {
  const current = currentTask();
  const view = lh.view(current);
  const parent = view.parent ?? view.parentTaskId;
  if (parent && (typeof parent !== 'object' || Object.keys(parent).length)) {
    fail(`task ${current} is a subtask; end commands require top-level tasks`, 4);
  }
  if (TERMINAL.has(view.status) && view.status !== 'completed') fail(`task ${current} is ${view.status}`, 4);
  if (view.status === 'completed' && !allowCompleted) {
    fail(`task ${current} is already completed and no recoverable work is recorded for it`, 4);
  }
  const attempts = f.attempts || [];
  if (role === 'implement') return attempts.find((item) => item.implementTaskId === current) || null;
  // Any verification round's task identifies the attempt. `verdict` then decides
  // whether that round is the current one; an old round must be able to find the
  // attempt so it can be told, explicitly, to do nothing.
  return attempts.find((item) => item.evaluatorTaskId === current || (item.verifications || []).some((v) => v.taskId === current)) || null;
};

function submitUnlocked(flags, loopCommand) {
  const id = flags.feature;
  if (typeof id !== 'string') fail('usage: loop submit --feature <id> --base <sha> --head <sha>');
  const cfg = requireLobe();
  const f = featureOf(features(), id);
  if (f.passes) fail(`${id} has already landed`, 4);
  if (f.state === 'blocked') fail(`${id} is blocked; the planner must unblock it`, 4);
  // The ledger decides whether a completed caller is a stale rerun or a recovery:
  // an attempt already holding an accepted candidate has recoverable work.
  const pre = (f.attempts || []).find((item) => item.implementTaskId === currentTask());
  const recoverable = Boolean(pre?.head && ['verifying', 'reverifying'].includes(pre.state));
  const attempt = attemptForTask(f, 'implement', { allowCompleted: recoverable });
  if (!attempt) fail(`current task ${currentTask()} is not a registered implementer task for ${id}`);
  if (FINISHED.has(attempt.state)) fail(`attempt ${attempt.id} is ${attempt.state}; nothing to submit`, 4);
  if (attempt.state === 'reverifying') {
    // The candidate was accepted and is being re-verified. The implementer has
    // nothing to do, and must not resubmit a different tree.
    console.log(`${attempt.id} is under re-verification; nothing to submit.`);
    return;
  }
  const c = contractOf(id);
  const contractHash = hash(c);
  if (contractHash !== attempt.contractHash || contractHash !== f.contractHash) {
    fail(`contract hash changed after dispatch: expected ${attempt.contractHash}, found ${contractHash}`);
  }
  const contract = { ...c, hash: contractHash };
  // Resume: the candidate was already recorded, so only the evaluator handoff may be missing.
  // A completed caller is acceptable here, because a lost completion response is exactly this state.
  if (attempt.state === 'verifying' && attempt.head) {
    // A resume must be for the candidate that was accepted. A different --head or
    // --base is a new submission and must not be reported as success.
    if (flags.head !== undefined) {
      const suppliedHead = commitSha(flags.head, '--head');
      if (suppliedHead !== attempt.head) fail(`attempt ${attempt.id} already submitted ${String(attempt.head).slice(0, 12)}; a different candidate cannot be resubmitted (supplied ${suppliedHead.slice(0, 12)})`);
    }
    if (flags.base !== undefined && commitSha(flags.base, '--base') !== attempt.base) fail(`base does not match attempt base ${attempt.base.slice(0, 12)}`);
    finishSubmit({ cfg, f, c: contract, attempt, loopCommand });
    const latest = attemptOf(featureOf(features(), id), attempt.number);
    console.log(`evaluator dispatched: ${latest.evaluatorTaskId}`);
    return;
  }
  const base = commitSha(flags.base, '--base');
  const head = commitSha(flags.head, '--head');
  if (base !== attempt.base) fail(`base ${base.slice(0, 12)} does not match attempt base ${attempt.base.slice(0, 12)}`);
  if (!fs.existsSync(attempt.worktree)) fail(`attempt worktree is missing: ${attempt.worktree}`, 4);
  const evidence = checkCandidate({ c, attempt, base, head });
  const manifest = {
    version: 1, feature: id, attempt: attempt.number, attemptId: attempt.id, base, head, branch: attempt.branch,
    contractHash, tree: evidence.tree, changedFiles: evidence.files, changes: evidence.changes, createdAt: new Date().toISOString(),
  };
  const manifestPath = path.join(DIR, 'candidates', `${attempt.id}.json`);
  save(manifestPath, manifest);
  // Record the accepted candidate AND that evaluation is now expected, BEFORE the
  // evaluator can exist. Every later invocation is a resume of this recorded state.
  update(id, (state) => {
    const current = attemptOf(state, attempt.number);
    current.head = head;
    current.candidate = rel(manifestPath);
    current.state = 'verifying';
    state.state = 'verifying';
  });
  finishSubmit({ cfg, f, c: contract, attempt: { ...attempt, head }, loopCommand });
  console.log(`submitted ${attempt.id} at ${head}`);
  const latest = attemptOf(featureOf(features(), id), attempt.number);
  console.log(`evaluator: ${latest.evaluatorTaskIdentifier || latest.evaluatorTaskId}`);
  console.log('current task completion requested');
}

/**
 * Start, or finish starting, the evaluator of an accepted attempt.
 * The ledger already says `verifying`; this only performs the task handoff.
 */
function finishSubmit({ cfg, f, c, attempt, loopCommand }) {
  dispatch({ cfg, f, c, attempt, role: 'evaluate', base: attempt.base, sha: attempt.head, loopCommand, key: handoffKey(f, attempt.number, 'evaluate', c.hash), comment: `Accepted ${attempt.id} candidate ${attempt.head}. Evaluator ${evaluationName(f, attempt.number)} dispatched.` });
  update(f.id, (state) => { attemptOf(state, attempt.number).state = 'verifying'; });
}

// ── verdict (evaluator) ───────────────────────────────────────────────────────

/**
 * Run one acceptance command so that a failure anywhere in it fails the command.
 *
 * `/bin/sh` returns the status of the last pipeline stage, so `failing | cat`
 * exits 0. That would let a failing acceptance command be recorded as a pass,
 * so acceptance runs under `bash -o pipefail`.
 *
 * A command that cannot be launched at all is reported separately from one that
 * ran and failed: bash prints "command not found" for that case, which is more
 * precise than treating every exit 127 as a missing binary (a test may legitimately
 * exit 127). Returns `{ unsupported }` when the command cannot be run safely.
 */
/**
 * An acceptance entry is a command string, or an object that opts in to a
 * deliberately tolerant rule: `{ "command": "… | head -1", "allowSigpipe": true }`.
 * The gate is closed by default; opting in is a statement on the record, because
 * SIGPIPE cannot be told apart from a producer killed before its own exit.
 */
export const commandOf = (entry) => (typeof entry === 'string' ? entry : String(entry?.command ?? ''));
export const sigpipeAllowed = (entry) => typeof entry === 'object' && entry !== null && entry.allowSigpipe === true;

const runAcceptance = (command, cwd, { allowSigpipe = false } = {}) => {
  const options = { cwd, encoding: 'utf8', timeout: 15 * 60 * 1000 };
  const bash = spawnSync('bash', ['--version'], { encoding: 'utf8' });
  if (bash.error || bash.status !== 0) {
    // No bash: a plain command is safe, but a pipeline cannot be made to fail
    // correctly, and silently running it anyway is exactly the bug this guards.
    if (/[|;&]/.test(command)) return { unsupported: 'acceptance uses a pipeline or list, which needs bash to fail correctly' };
    const result = spawnSync(command, { ...options, shell: true });
    if (result.error?.code === 'ENOENT') return { ...result, notLaunched: true };
    return result;
  }
  // `-e` as well as `pipefail`: pipefail covers pipelines, while `-e` makes a
  // failing command in a `;` list fail the whole acceptance command. Without it,
  // `failing; succeeding` exits 0 and a failed candidate is recorded as a pass.
  const result = spawnSync('bash', ['-o', 'pipefail', '-e', '-c', command], options);
  // Opt-in only: the contract author has said this command deliberately closes
  // the pipe early. Without it, 141 is a failure (see the note below).
  if (allowSigpipe && result.status === 141) return { ...result, status: 0, sigpipe: true };
  // 141 (SIGPIPE) is NOT mapped to success. `pipefail` reports the rightmost
  // non-zero stage, so 141 proves only that some stage was killed by SIGPIPE — it
  // cannot distinguish `seq | head` from a producer killed before reaching its own
  // failing exit. A gate must fail closed; contracts must not close the pipe early.
  if (/\bcommand not found\b|\bNo such file or directory\b/.test(`${result.stderr || ''}${result.stdout || ''}`) && result.status === 127) {
    return { ...result, notLaunched: true };
  }
  return result;
};

function verifyCandidate({ f, c, attempt, sha, round = 1 }) {
  const commands = (c.acceptance?.commands || []).filter(Boolean);
  const changedFiles = git(['diff', '--name-status', `${attempt.base}..${sha}`]).stdout;
  const file = receiptFile(attempt, sha, round);
  const logFile = file.replace(/\.json$/, '.log');
  const baseReceipt = { version: 1, feature: f.id, attempt: attempt.number, attemptId: attempt.id, round, sha, base: attempt.base, contractHash: attempt.contractHash, changedFiles, createdAt: new Date().toISOString() };
  const finish = (result, log, extra = {}) => {
    fs.mkdirSync(path.dirname(logFile), { recursive: true });
    fs.writeFileSync(logFile, `${log.join('\n')}\n`);
    const receipt = { ...baseReceipt, result, ...extra, log: rel(logFile) };
    save(file, receipt);
    return receipt;
  };
  // A contract with no acceptance commands cannot verify anything. That is the
  // contract's fault, not the implementation's: treating it as `fail` would burn
  // every attempt with no useful feedback. It is reported as an error, so the
  // planner is told and no attempt is spent.
  if (!commands.length) return finish('error', ['no acceptance commands configured'], { commands: [], error: 'contract has no acceptance commands configured' });
  const worktree = path.join(DIR, 'worktrees', `verify-${attempt.id}-${sha.slice(0, 12)}-${process.pid}-${Date.now().toString(36)}`);
  const log = [`feature: ${f.id}`, `attempt: ${attempt.number}`, `sha: ${sha}`, `base: ${attempt.base}`, `contractHash: ${attempt.contractHash}`];
  const results = [];
  let before = '';
  let after = '';
  try {
    git(['worktree', 'add', '--detach', worktree, sha]);
    before = git(['status', '--porcelain', '-uno'], worktree).stdout;
    log.push(`tree before: ${before ? 'DIRTY' : 'clean'}`, '');
    let failed = false;
    // A command that could not be run at all is an environment problem, not a
    // test result: a missing binary (exit 127), a signal, or a timeout. Treating
    // those as `fail` would spend an implementation attempt on a broken machine.
    const unrunnable = [];
    for (const entry of commands) {
      const command = commandOf(entry);
      // An entry with no command would run `bash -e -c ''`, exit 0, and record a
      // pass for a check that never ran. That must fail closed.
      if (!String(command).trim()) {
        log.push('could not run: empty acceptance command', '');
        unrunnable.push({ command, reason: 'empty acceptance command' });
        continue;
      }
      log.push(`$ ${command}`);
      // `/bin/sh` reports the status of the LAST pipeline stage, so
      // `failing-cmd | cat` would exit 0 and a failing acceptance command would
      // be recorded as a pass. Acceptance runs under `bash -o pipefail` so any
      // failed stage fails the command. Where bash is unavailable the command is
      // run directly only if it contains no pipeline; otherwise it is an error.
      const result = runAcceptance(command, worktree, { allowSigpipe: sigpipeAllowed(entry) });
      if (result.unsupported) {
        log.push(`could not run safely: ${result.unsupported}`, '');
        unrunnable.push({ command, reason: result.unsupported });
        continue;
      }
      const reason = result.error?.code === 'ETIMEDOUT' ? 'timed out'
        : result.signal ? `killed by ${result.signal}`
        : result.notLaunched ? 'command not found'
        : result.status === 126 ? 'not executable'
        : result.error ? result.error.message
        : null;
      if (reason) {
        log.push(`could not run: ${reason}`, '');
        unrunnable.push({ command, reason });
        continue;
      }
      log.push(`${result.stdout || ''}${result.stderr || ''}`.trim(), `exit: ${result.status}`, '');
      results.push({ command, exit: result.status });
      if (result.status !== 0) failed = true;
    }
    after = git(['status', '--porcelain', '-uno'], worktree).stdout;
    log.push(`tree after: ${after ? 'DIRTY' : 'clean'}`);
    if (unrunnable.length) {
      const message = `acceptance could not run: ${unrunnable.map((item) => `${item.command} (${item.reason})`).join('; ')}`;
      log.push(`result: error`, '', message);
      return finish('error', log, { commands: results, unrunnable, treeBefore: before, treeAfter: after, error: message });
    }
    const result = before || after || failed ? 'fail' : 'pass';
    log.push(`result: ${result}`, '', 'changed files:', changedFiles || '(none)');
    return finish(result, log, { commands: results, treeBefore: before, treeAfter: after });
  } catch (error) {
    log.push(`verifier error: ${error.message}`);
    return finish('error', log, { commands: results, treeBefore: before, treeAfter: after, error: error.message });
  } finally {
    git(['worktree', 'remove', '--force', worktree], ROOT, true);
  }
}

/**
 * Complete the caller's bookkeeping. Terminal outcomes are written to the ledger
 * by the caller *before* this runs, so an interruption here is a pure rerun.
 * Only terminal outcomes wake the planner; a routine retry does not.
 *
 * The notification is at-least-once on purpose. The "already notified" marker is
 * saved only AFTER the send succeeds, so a failed send is retried on the next
 * run. The cost is a possible duplicate if the send works and the save fails;
 * for a wake-up, a rare repeat is far better than silence, since nothing else
 * resumes the loop.
 */
/**
 * Read `.loop/handoffs.json` strictly. The lenient `json()` helper swallows a
 * parse error and returns the fallback, and a caller that then writes the result
 * back would replace an entire corrupt ledger with one key. A corrupt ledger must
 * stop the command instead.
 */
function handoffLedger() {
  try {
    const text = fs.readFileSync(paths.handoffs, 'utf8');
    const parsed = JSON.parse(text);
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('not an object');
    return parsed;
  } catch (error) {
    if (error.code === 'ENOENT') return {};
    throw new LoopError(`handoff ledger ${paths.handoffs} is unreadable (${error.message}); repair or remove it before rerunning`, 4);
  }
}
const writeLedger = (ledger) => save(paths.handoffs, ledger);
/** Run `mutate` on the ledger and persist it in one step. */
const updateLedger = (mutate) => { const ledger = handoffLedger(); mutate(ledger); writeLedger(ledger); return ledger; };

function closeCaller({ cfg, comment, notify }) {
  const caller = currentTask();
  const callerStatus = () => lh.view(caller).status;
  // The comment is recorded as posted before it is sent, so a rerun never posts
  // the same outcome twice. Completion is deferred until the agent run ends, so
  // without this every rerun inside one run would repeat the comment.
  const commentKey = `comment:${caller}`;
  if (!handoffLedger()[commentKey] && !TERMINAL.has(callerStatus())) {
    updateLedger((ledger) => { ledger[commentKey] = { at: new Date().toISOString() }; });
    lh.comment(caller, comment);
  }
  if (!TERMINAL.has(callerStatus())) lh.complete(caller);
  const origin = plannerOrigin(cfg);
  if (notify && origin) {
    const key = `notify:${caller}:${notify}`;
    // Sent first and marked afterwards, so a failed send is retried on the next run.
    if (!handoffLedger()[key]) {
      lh.notify({ topicId: origin.topicId, agentId: origin.agentId, content: comment });
      updateLedger((ledger) => { ledger[key] = { at: new Date().toISOString() }; });
    }
  }
}

/** Provision the next implementer attempt after a recorded FAIL. Idempotent. */
function provisionRetry(f, c, attempt) {
  const base = git(['rev-parse', config().baseBranch]).stdout;
  if (!ancestor(c.base, base)) fail(`${config().baseBranch} no longer contains contract base ${c.base.slice(0, 12)}`, 4);
  let next;
  update(f.id, (state) => { next = ensureAttempt(state, attempt.number + 1, base, c.hash); });
  return next;
}
/**
 * Whether a retry's handoff to the next attempt has already been carried through.
 *
 * The retry is "done" once the next attempt's implementer has a task recorded in
 * the ledger. Until then the handoff may have been interrupted at any point and a
 * rerun must finish it; after that point a rerun is a stale replay and must leave
 * the live next attempt alone.
 */
const retryHandoffDone = (f, attempt) => {
  const next = attemptOf(f, attempt.number + 1);
  if (!next?.implementTaskId) return false;
  // A task id is not proof of dispatch: the handoff registers the task before it
  // starts it, so a crash in between leaves a backlog task with no agent run.
  // Only a topic with an operation ID means the implementer is really running.
  try {
    return lh.topics(next.implementTaskId).some((topic) => topic.operationId);
  } catch {
    return false;
  }
};

/**
 * Resume (or perform) the retry handoff recorded by an earlier invocation.
 *
 * A retry only ever moves forward:
 *   - If the next attempt is FINISHED (exhausted, landed, error…), it has had
 *     its effect and is never re-dispatched. This is a stale replay.
 *   - If the next attempt's handoff is already complete, its implementer has a
 *     task and is live. Leave it untouched: this is a stale replay too.
 *   - Otherwise the next attempt exists but was left half-dispatched by a crash
 *     (no task recorded yet). It is never re-provisioned; the handoff runs and
 *     recovers a lost `task create` by finding the task by name.
 *   - Only when no next attempt exists is one provisioned.
 *
 * The ledger names attempt N+1 as current BEFORE its implementer is dispatched,
 * so the implementer can never run ahead of the ledger.
 */
function resumeRetry({ cfg, f, c, attempt, loopCommand }) {
  const existing = attemptOf(featureOf(features(), f.id), attempt.number + 1);
  if (existing && (FINISHED.has(existing.state) || retryHandoffDone(featureOf(features(), f.id), attempt))) {
    return { stale: true, attempt: existing };
  }
  const next = existing || provisionRetry(f, c, attempt);
  update(f.id, (state) => {
    const item = attemptOf(state, next.number);
    // A live attempt keeps its own state (`verifying` is never stepped back).
    if (!LIVE.has(item.state)) item.state = 'implementing';
    state.currentAttempt = next.number;
    state.state = item.state;
  });
  // Count it before dispatching, for the same reason as taskCreate.
  update(f.id, (state) => { markSpent(attemptOf(state, next.number)); });
  dispatch({ cfg, f, c, attempt: next, role: 'implement', base: next.base, repairNotes: attempt.repairNotes || '', loopCommand, key: handoffKey(f, next.number, 'implement', c.hash), comment: attempt.outcome?.comment || `Starting attempt ${next.number}.` });
  return { stale: false, attempt: next };
}

/**
 * Dispatch (or resume) the next verification round of the SAME attempt.
 *
 * The candidate SHA never changes and no implementer is dispatched, so this costs
 * no implementation attempt; `maxVerifications` is the only bound. The handoff is
 * keyed by round, so a rerun is idempotent and recovers a lost `task create` by
 * name.
 */
function resumeReverify({ cfg, f, c, attempt, loopCommand, closeCaller = true }) {
  const target = attempt.outcome?.to;
  if (!target) fail(`${f.id} a${attempt.number} has no recorded re-verification round`, 4);
  const cap = maxVerifications(cfg);
  if (target > cap) fail(`${f.id} a${attempt.number} has no verification rounds left (cap ${cap})`, 4);
  dispatch({
    cfg,
    f,
    c,
    attempt,
    role: 'evaluate',
    base: attempt.base,
    sha: attempt.head,
    round: target,
    loopCommand,
    key: handoffKey(f, attempt.number, 'evaluate', c.hash, target),
    comment: `Re-verifying ${String(attempt.head).slice(0, 12)} (round ${target} of ${cap}).`,
    closeCaller,
  });
  update(f.id, (state) => {
    const item = attemptOf(state, attempt.number);
    item.state = 'verifying';
    state.state = 'verifying';
  });
  return target;
}

function verdictUnlocked(flags, loopCommand) {
  const id = flags.feature;
  if (typeof id !== 'string') fail('usage: loop verdict --feature <id> --sha <sha> --result pass|fail|contract_defect|error --summary "..."');
  const claimed = flags.result;
  if (!['pass', 'fail', 'contract_defect', 'error'].includes(claimed)) fail('--result must be pass, fail, contract_defect or error');
  const summary = typeof flags.summary === 'string' ? flags.summary.trim() : '';
  const notes = typeof flags.notes === 'string' ? fs.readFileSync(path.resolve(flags.notes), 'utf8') : '';
  if (!summary && !notes) fail('--summary or --notes is required so the outcome has a reason');
  const cfg = requireLobe();
  const f = featureOf(features(), id);
  if (f.state === 'blocked') fail(`${id} is blocked; nothing to evaluate`, 4);
  // A completed evaluator is recoverable when an outcome is already recorded.
  // A superseded round is included here so that it can find its attempt and be
  // told, explicitly, to do nothing — rather than reporting a confusing error.
  const pre = (f.attempts || []).find((item) => item.evaluatorTaskId === currentTask() || (item.verifications || []).some((v) => v.taskId === currentTask()));
  const attempt = attemptForTask(f, 'evaluate', { allowCompleted: Boolean(pre?.outcome) });
  if (!attempt) fail(`current task ${currentTask()} is not a registered evaluator task for ${id}`);
  const c = contractOf(id);
  const contractHash = hash(c);
  if (contractHash !== attempt.contractHash || contractHash !== f.contractHash) {
    fail(`contract hash changed after dispatch: expected ${attempt.contractHash}, found ${contractHash}`);
  }

  // Only the CURRENT verification round may act. A superseded round's outcome is
  // already recorded and a later round owns the candidate; letting it continue
  // would let a stale agent drive work. This is checked before anything else.
  const round = currentRound(attempt);
  const cap = maxVerifications(cfg);
  if (attempt.evaluatorTaskId && attempt.evaluatorTaskId !== currentTask()) {
    console.log(`${id} a${attempt.number}: this task is verification round ${roundOfTask(attempt, currentTask())}; round ${round} is current. Nothing to do.`);
    return;
  }

  const sha = commitSha(flags.sha, '--sha');
  if (sha !== attempt.head) fail(`supplied SHA ${sha.slice(0, 12)} is not dispatched candidate ${String(attempt.head).slice(0, 12)}`);

  // Already recorded by an earlier invocation: finish whatever it was interrupted
  // before. This is only a resume for THIS round. An outcome recorded by an
  // EARLIER round — a re-verification that has since been dispatched — is not a
  // reason to skip evaluating, because the new round must do its own work.
  const recordedByThisRound = attempt.outcome && (attempt.outcome.kind !== 'reverify' || attempt.outcome.from === round);
  if (recordedByThisRound) {
    const outcome = attempt.outcome;
    const later = (f.attempts || []).some((item) => item.number > attempt.number);
    let applied = true;
    if (outcome.kind === 'retry') {
      applied = !resumeRetry({ cfg, f, c: { ...c, hash: contractHash }, attempt, loopCommand }).stale;
    } else if (outcome.kind === 'reverify') {
      // The next round was recorded but its evaluator may never have started.
      resumeReverify({ cfg, f: featureOf(features(), id), c: { ...c, hash: contractHash }, attempt: attemptOf(featureOf(features(), id), attempt.number), loopCommand });
    }
    // Routine retries and re-verifications never notify; a stale replay of a
    // terminal outcome must not notify again for work a later attempt superseded.
    const notify = outcome.kind === 'retry' || outcome.kind === 'reverify' || later ? null : outcome.kind;
    closeCaller({ cfg, comment: outcome.comment, notify });
    console.log(applied ? outcome.comment : `${id} a${attempt.number}: outcome already recorded; a later attempt is finished.`);
    return;
  }

  const branch = git(['rev-parse', '--abbrev-ref', 'HEAD']).stdout;
  if (branch !== cfg.baseBranch) fail(`must run verdict from ${cfg.baseBranch} (currently ${branch})`, 4);

  // The base branch may already be at the candidate (a crash between the merge
  // and the ledger write). That is never trusted on its own, and neither is a
  // receipt file on disk: acceptance is re-run at the exact SHA right now, so the
  // verdict comes from evidence produced in this invocation.
  const baseAlreadyAtCandidate = git(['rev-parse', 'HEAD']).stdout === sha;
  const receipt = verifyCandidate({ f, c, attempt, sha, round });
  // An infrastructure failure is never an implementation failure.
  const effective = claimed === 'contract_defect' || claimed === 'error' ? claimed
    : receipt.result === 'error' ? 'error'
    : receipt.result === 'pass' ? claimed : 'fail';
  const receiptPath = rel(receiptFile(attempt, sha, round));
  // When the verifier itself could not run, its reason is the most useful thing
  // in the notification: say why, not only that intervention is required.
  const verifierReason = receipt.result === 'error' && receipt.error ? receipt.error : '';
  const note = [verifierReason, summary, notes].filter(Boolean).join('\n\n');
  // One ledger write per outcome. The attempt state and the feature's `passes`
  // flag are set together, so there is no window where an attempt reads
  // `landed` while the feature still reads as not passed.
  const record = (outcome) => {
    // Every outcome remembers which verification round produced it, so a later
    // round is not mistaken for a replay of an earlier one.
    if (outcome.outcome) outcome.outcome.from = outcome.outcome.from ?? round;
    return update(id, (state) => {
      Object.assign(attemptOf(state, attempt.number), outcome);
      state.passes = state.passes || outcome.state === 'landed';
      // A landed attempt completes the feature: `loop status` reads the feature state as `done`.
      state.state = outcome.state === 'landed' ? 'done' : outcome.state;
    });
  };

  // If the candidate is already on the base branch, a FAIL must not dispatch a
  // retry: the next attempt would be built on a base that already contains the
  // rejected code. Record it as an error for the planner instead.
  if (baseAlreadyAtCandidate && effective === 'fail') {
    const comment = `${id} a${attempt.number}: ERROR at ${sha}. Acceptance failed, but the base branch already contains this candidate, so a retry cannot be dispatched; planner intervention required.`;
    record({ state: 'error', error: 'acceptance failed on a landed candidate', receipt: receiptPath, outcome: { kind: 'error', comment } });
    closeCaller({ cfg, comment, notify: 'error' });
    console.log(comment);
    return;
  }

  if (effective === 'pass') {
    const current = git(['rev-parse', 'HEAD']).stdout;
    if (current !== sha && current !== attempt.base) {
      const comment = `${id} a${attempt.number}: ERROR at ${sha}. Base moved from ${attempt.base.slice(0, 12)} to ${current.slice(0, 12)} before landing; planner intervention required.`;
      record({ state: 'error', error: 'base moved', receipt: receiptPath, outcome: { kind: 'error', comment } });
      closeCaller({ cfg, comment, notify: 'error' });
      console.log(comment);
      return;
    }
    {
      if (current !== sha) {
        const merged = git(['merge', '--ff-only', sha], ROOT, true);
        if (merged.status !== 0) {
          const comment = `${id} a${attempt.number}: ERROR at ${sha}. Fast-forward failed: ${(merged.stderr || merged.stdout).trim()}`.trim();
          record({ state: 'error', error: 'fast-forward failed', receipt: receiptPath, outcome: { kind: 'error', comment } });
          closeCaller({ cfg, comment, notify: 'error' });
          console.log(comment);
          return;
        }
      }
      const mergeSha = git(['rev-parse', 'HEAD']).stdout;
      const comment = `${id} a${attempt.number}: PASS at ${sha}. ${note} Landed as ${mergeSha}.`.trim();
      // `record` sets the attempt to `landed` and the feature's `passes` in one write.
      record({ state: 'landed', mergeSha, receipt: receiptPath, outcome: { kind: 'pass', comment } });
      closeCaller({ cfg, comment, notify: 'pass' });
      console.log(comment);
      return;
    }
  }

  if (effective === 'fail') {
    // The budget counts attempts an implementer was really dispatched for, not
    // the attempt's ordinal: a contract defect or an environment error earlier
    // in the feature must not use up a real implementation attempt.
    const current = featureOf(features(), id);
    const spent = spentAttempts(current);
    // This attempt itself already counts, so a retry is allowed while fewer than
    // `maxAttempts` attempts in total have been dispatched.
    if (spent < effectiveMaxAttempts(cfg, current)) {
      const comment = `${id} a${attempt.number}: FAIL at ${sha}. ${note}`;
      // Record the retry intent before anything is provisioned or dispatched.
      record({ state: 'retrying', repairNotes: note, receipt: receiptPath, outcome: { kind: 'retry', comment, at: new Date().toISOString() } });
      const retry = resumeRetry({ cfg, f, c: { ...c, hash: contractHash }, attempt: attemptOf(featureOf(features(), id), attempt.number), loopCommand });
      if (retry.stale) {
        // A later attempt already finished here. This replay has had its effect.
        closeCaller({ cfg, comment: retry.attempt.outcome?.comment || comment, notify: null });
        console.log(`${id} a${attempt.number}: outcome already recorded; a later attempt is finished.`);
        return;
      }
      closeCaller({ cfg, comment, notify: null });
      console.log(comment);
      return;
    }
    const budget = effectiveMaxAttempts(cfg, current);
    const comment = `${id} a${attempt.number}: FAIL at ${sha}. ${note} Attempt budget exhausted (${spent} of ${budget} implementation attempts); planner intervention required. Grant more with \`loop feature extend ${id} --by 1 --reason "..."\`.`;
    record({ state: 'exhausted', receipt: receiptPath, blockedReason: `exhausted: ${spent} implementation attempts failed`, outcome: { kind: 'exhausted', comment } });
    closeCaller({ cfg, comment, notify: 'exhausted' });
    console.log(comment);
    return;
  }

  if (effective === 'contract_defect') {
    const comment = `${id} a${attempt.number}: CONTRACT_DEFECT at ${sha}. ${note} Planner intervention required.`;
    record({ state: 'contract_defect', error: note, receipt: receiptPath, outcome: { kind: 'contract_defect', comment } });
    // The contract's fault, not the implementation's: the attempt is returned.
    update(id, (state) => { refundAttempt(attemptOf(state, attempt.number), 'contract_defect'); });
    closeCaller({ cfg, comment, notify: 'contract_defect' });
    console.log(comment);
    return;
  }

  // ERROR means the verifier could not run, so the CANDIDATE has not been judged.
  // Re-verify the same SHA in a fresh evaluator rather than sending the
  // implementer back to redo work nobody found fault with. This costs no
  // implementation attempt; the round count is what bounds it.
  if (round < cap) {
    const comment = `${id} a${attempt.number}: ERROR at ${sha} (verification ${round} of ${cap}). ${note}`;
    record({ state: 'reverifying', error: note, receipt: receiptPath, outcome: { kind: 'reverify', from: round, to: round + 1, comment } });
    resumeReverify({ cfg, f: featureOf(features(), id), c: { ...c, hash: contractHash }, attempt: attemptOf(featureOf(features(), id), attempt.number), loopCommand });
    closeCaller({ cfg, comment, notify: null });
    console.log(`${comment} Re-verifying the same candidate (round ${round + 1} of ${cap}).`);
    return;
  }
  const comment = `${id} a${attempt.number}: ERROR at ${sha} (verification ${round} of ${cap}). ${note} No verification rounds left; planner intervention required.`;
  record({ state: 'error', error: note, receipt: receiptPath, outcome: { kind: 'error', comment } });
  closeCaller({ cfg, comment, notify: 'error' });
  console.log(comment);
}

/**
 * Adopt a revised contract so the next attempt is dispatched under it.
 *
 * Allowed whenever no attempt is live and nothing has landed. The usual case is
 * right after CONTRACT_DEFECT, but it must also work when the contract was edited
 * again after an earlier accept: `task create` refuses on a changed hash and
 * points here, so refusing here as well would leave the feature with no command
 * that can progress it.
 */
function acceptContractUnlocked(pos) {
  const id = pos[0];
  if (!id) fail('usage: loop contract accept <id>');
  const c = contractOf(id);
  const contractHash = hash(c);
  const f = featureOf(features(), id);
  if (f.passes) fail(`${id} has already landed`, 4);
  const live = (f.attempts || []).filter((item) => LIVE.has(item.state));
  if (live.length) fail(`${id} has a live attempt (a${live[0].number}, ${live[0].state}); let it finish before changing the contract`, 4);
  const revised = f.contractHash !== contractHash;
  update(id, (state) => {
    for (const item of state.attempts || []) if (item.state === 'contract_defect') item.state = 'superseded';
    state.contractHash = contractHash;
    // Resume from the state the feature actually has, so an exhausted or errored
    // feature is not silently presented as ready for work.
    const last = (state.attempts || []).at(-1);
    state.state = revised ? 'open' : (last && FINISHED.has(last.state) && last.state !== 'superseded' ? last.state : 'open');
  });
  console.log(revised
    ? `accepted revised contract for ${id} (${contractHash.slice(0, 12)}); the next attempt uses it`
    : `contract for ${id} is already current (${contractHash.slice(0, 12)}); nothing to accept`);
}

/** Read a command's `--feature` without trusting anything else about the args. */
const featureArg = (flags) => (typeof flags?.feature === 'string' ? flags.feature : null);

/**
 * Ledger writes are serialised outside this process.
 *
 * Every command that can write the ledger re-executes itself under `flock`
 * (bin/loop.mjs) for the whole command, so overlapping invocations cannot both
 * read the same "before" state. The kernel releases the lock when the process
 * exits, which is why there is no reclaim path here and nothing to wedge: a
 * crash leaves a file behind but no held lock.
 */
export function withLedgerLock(body) {
  return body();
}

export function taskCreate(pos, flags, loopCommand) {
  return withLedgerLock(() => taskCreateUnlocked(pos, flags, loopCommand), pos[0]);
}
export function submit(flags, loopCommand) {
  return withLedgerLock(() => submitUnlocked(flags, loopCommand), featureArg(flags));
}
export function verdict(flags, loopCommand) {
  return withLedgerLock(() => verdictUnlocked(flags, loopCommand), featureArg(flags));
}
/**
 * Give one feature more implementation attempts, deliberately and on the record.
 *
 * Raising `maxAttempts` in config is the wrong tool: it applies to every feature,
 * it leaves no trace in the ledger, and it is easy to leave raised. An extension
 * is per feature, needs a reason, and sits next to the attempts it pays for.
 */
export function extendFeature(pos, flags) {
  const id = pos[0];
  if (!id) fail('usage: loop feature extend <id> --by <n> --reason "why"');
  const by = flags.by === undefined ? 1 : Number(flags.by);
  if (!Number.isInteger(by) || by < 1) fail('--by must be a whole number of attempts, at least 1', 2);
  if (by > 10) fail('--by is limited to 10 attempts at a time', 2);
  const reason = typeof flags.reason === 'string' ? flags.reason.trim() : '';
  if (!reason) fail('--reason is required: an extension is a decision and is recorded', 2);
  const f = featureOf(features(), id);
  if (f.passes) fail(`${id} has already landed`, 4);
  if (!['exhausted', 'error'].includes(f.state)) fail(`${id} is ${f.state}; only an exhausted or errored feature can be extended`, 4);
  const live = (f.attempts || []).find((item) => LIVE.has(item.state));
  if (live) fail(`${id} a${live.number} is ${live.state}; let it finish before extending the budget`, 4);
  update(id, (current) => {
    current.extraAttempts = (current.extraAttempts || 0) + by;
    current.extensions = [...(current.extensions || []), { by, reason, at: new Date().toISOString() }];
    current.state = 'open';
  });
  const total = effectiveMaxAttempts(config(), featureOf(features(), id));
  console.log(`extended ${id} by ${by} attempt${by === 1 ? '' : 's'} (budget now ${total}); reason: ${reason}`);
}

export function acceptContract(pos) {
  return withLedgerLock(() => acceptContractUnlocked(pos), pos[0]);
}
