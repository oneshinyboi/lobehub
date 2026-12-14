#!/usr/bin/env node
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import * as flow from './flow.mjs';

const ROOT = process.cwd();
const DIR = path.join(ROOT, '.loop');
const CONFIG_PATH = path.join(DIR, 'config.json');
const FEATURES_PATH = path.join(DIR, 'features.json');
const TASKS_PATH = path.join(DIR, 'tasks.json');
const RECEIPTS_PATH = path.join(DIR, 'receipts.json');
const LH = process.env.LOOP_LH || 'lh';
// LobeHub Desktop 2.3.7 does not pass LOBEHUB_AGENT_ID to `lh task comment`,
// so the CLI refuses to attribute a comment when LOBEHUB_OPERATION_ID is set.
// The run exposes the process agent; use it as the author for child `lh` calls.
if (!process.env.LOBEHUB_AGENT_ID && process.env.LOBEHUB_PROCESS_AGENT) {
  process.env.LOBEHUB_AGENT_ID = process.env.LOBEHUB_PROCESS_AGENT;
}

// LobeHub Desktop 2.3.7 does not pass LOBEHUB_AGENT_ID to `lh task comment`,
// so the CLI refuses to attribute a comment when LOBEHUB_OPERATION_ID is set.
// The run exposes the process agent; use it as the author for child `lh` calls.
if (!process.env.LOBEHUB_AGENT_ID && process.env.LOBEHUB_PROCESS_AGENT) {
  process.env.LOBEHUB_AGENT_ID = process.env.LOBEHUB_PROCESS_AGENT;
}

const argv = process.argv.slice(2);
const cmd = argv.shift();

const out = (s = '') => process.stdout.write(s + '\n');
const die = (msg, code = 1) => { process.stderr.write(`loop: ${msg}\n`); process.exit(code); };
const exists = (p) => fs.existsSync(p);
const readJson = (p, fallback) => { try { return JSON.parse(fs.readFileSync(p, 'utf8')); } catch { return fallback; } };
const writeJson = (p, v) => { fs.mkdirSync(path.dirname(p), { recursive: true }); fs.writeFileSync(p, JSON.stringify(v, null, 2) + '\n'); };
const writeIfAbsent = (p, s, mode) => { if (exists(p)) return false; fs.mkdirSync(path.dirname(p), { recursive: true }); fs.writeFileSync(p, s); if (mode) fs.chmodSync(p, mode); return true; };
const git = (args, cwd = ROOT, allowFail = false) => {
  const r = spawnSync('git', args, { cwd, encoding: 'utf8' });
  if (r.status !== 0 && !allowFail) throw new Error(`git ${args.join(' ')} failed: ${(r.stderr || '').trim()}`);
  return { status: r.status, stdout: (r.stdout || '').trim(), stderr: (r.stderr || '').trim() };
};
// Acceptance runs under bash with pipefail and -e, so a failing command cannot be
// hidden by a pipeline or a `;` list. The legacy path needs the same guarantee as
// the task chain, because `land` reads these receipts.
const sh = (command, cwd, { allowSigpipe = false } = {}) => {
  const bash = spawnSync('bash', ['--version'], { encoding: 'utf8' });
  if (!bash.error && bash.status === 0) {
    const result = spawnSync('bash', ['-o', 'pipefail', '-e', '-c', command], { cwd, encoding: 'utf8', timeout: 15 * 60 * 1000 });
    // 141 (SIGPIPE) is a failure unless the contract entry opted in: it cannot be
    // distinguished from a producer killed before its own failing exit.
    if (allowSigpipe && result.status === 141) return { ...result, status: 0, sigpipe: true };
    return result;
  }
  return spawnSync(command, { cwd, shell: true, encoding: 'utf8', timeout: 15 * 60 * 1000 });
};
const parseFlags = (args) => {
  const flags = {}; const pos = [];
  // Short flags that take a value. Without this, a documented form such as
  // `task comment <id> -m "message"` put `-m` and its message into the
  // positional arguments, and the command could only print its usage.
  const shortWithValue = new Set(['-m', '-p', '-L', '-k', '-s', '-t', '-d', '-c', '-i', '-n']);
  for (let i = 0; i < args.length; i++) {
    const a = args[i];
    if (a.startsWith('--')) {
      const k = a.slice(2);
      if (args[i + 1] && !args[i + 1].startsWith('--')) { flags[k] = args[++i]; } else { flags[k] = true; }
    } else if (shortWithValue.has(a)) {
      flags[a.slice(1)] = args[++i];
    } else if (/^-[a-zA-Z]$/.test(a)) {
      flags[a.slice(1)] = true;
    } else pos.push(a);
  }
  return { flags, pos };
};
const loadConfig = () => { if (!exists(CONFIG_PATH)) die('no .loop/config.json — run `loop init` first'); return readJson(CONFIG_PATH, {}); };
const loadFeatures = () => { if (!exists(FEATURES_PATH)) die('no .loop/features.json — run `loop init` first'); return readJson(FEATURES_PATH, { features: [] }); };
const saveFeatures = (f) => writeJson(FEATURES_PATH, f);
const featureById = (f, id) => { const x = f.features.find((x) => x.id === id); if (!x) die(`unknown feature ${id}`); return x; };
const contractPath = (id) => path.join(DIR, 'contracts', `${id}.json`);
const loadContract = (id) => { const p = contractPath(id); if (!exists(p)) die(`no contract for ${id}`); return readJson(p, {}); };
const saveContract = (id, c) => writeJson(contractPath(id), c);

const renderContract = (c) => {
  const lines = [];
  lines.push(`# ${c.id} — ${c.title}`, '');
  lines.push(`Base: \`${c.base}\`  `);
  lines.push(`Branch: \`${c.branch}\`  `);
  lines.push(`Status: ${c.status || 'draft'}`, '');
  if (c.description) lines.push(c.description, '');
  lines.push('## Paths', '');
  (c.paths || []).forEach((p) => lines.push(`- \`${p}\``));
  if (!(c.paths || []).length) lines.push('- (none declared)');
  lines.push('', '## Provides', '');
  (c.provides || []).forEach((p) => lines.push(`- ${p}`));
  if (!(c.provides || []).length) lines.push('- (none)');
  lines.push('', '## Invariants', '');
  (c.invariants || []).forEach((p) => lines.push(`- ${p}`));
  if (!(c.invariants || []).length) lines.push('- (none)');
  lines.push('', '## Acceptance', '');
  ((c.acceptance && c.acceptance.commands) || []).forEach((p) => lines.push(`- \`${flow.commandOf(p)}\``));
  if (!((c.acceptance && c.acceptance.commands) || []).length) lines.push('- (none — add at least one command)');
  lines.push('', '## Manual checks', '');
  ((c.acceptance && c.acceptance.manual) || []).forEach((p) => lines.push(`- ${p}`));
  if (!((c.acceptance && c.acceptance.manual) || []).length) lines.push('- (none)');
  lines.push('', '## Test policy', '');
  const tp = c.testPolicy || {};
  lines.push(`- new tests: ${tp.newTests || 'allowed'}`);
  lines.push(`- modify existing: ${tp.modifyExisting || 'needs_approval'}`);
  lines.push(`- delete: ${tp.delete || 'forbidden'}`);
  lines.push(`- skip/only: ${tp.skipOrOnly || 'forbidden'}`);
  lines.push(`- approved existing-test modifications: ${(tp.allowedModifications || []).join(', ') || '(none)'}`);
  lines.push('', '## Out of scope', '');
  (c.outOfScope || []).forEach((p) => lines.push(`- ${p}`));
  if (!(c.outOfScope || []).length) lines.push('- (none)');
  lines.push('');
  return lines.join('\n');
};

function init(flags) {
  const r = git(['rev-parse', '--git-dir'], ROOT, true);
  if (r.status !== 0) die('not a git repository');
  const project = flags.project || path.basename(ROOT);
  const branch = git(['rev-parse', '--abbrev-ref', 'HEAD']).stdout || 'main';
  fs.mkdirSync(path.join(DIR, 'contracts'), { recursive: true });
  fs.mkdirSync(path.join(DIR, 'candidates'), { recursive: true });
  fs.mkdirSync(path.join(DIR, 'evaluations'), { recursive: true });
  fs.mkdirSync(path.join(DIR, 'worktrees'), { recursive: true });
  writeIfAbsent(CONFIG_PATH, JSON.stringify({
    version: 1,
    project,
    baseBranch: branch,
    worktreeRoot: '.loop/worktrees',
    featuresFile: '.loop/features.json',
    agents: { planner: '', implementer: '', evaluator: '' },
    lobe: { enabled: false, originAgent: '', originTopic: '' },
    acceptance: { commands: [] },
    maxAttempts: 2
  }, null, 2) + '\n');
  writeIfAbsent(FEATURES_PATH, JSON.stringify({ version: 1, project, features: [] }, null, 2) + '\n');
  writeIfAbsent(path.join(DIR, 'spec.md'), `# ${project} — spec\n\n## Outcome\n\n## Users\n\n## Constraints\n\n## Non-goals\n\n## Acceptance\n`);
  writeIfAbsent(path.join(DIR, 'repo-notes.md'), `# Repo notes\n\nDurable knowledge for every implementer session. Keep it short.\n\n## Commands\n- install:\n- dev:\n- test:\n- typecheck:\n\n## Conventions\n-\n\n## Gotchas\n-\n\n## Dead ends\n-\n`);
  writeIfAbsent(path.join(DIR, 'init.sh'), `#!/usr/bin/env sh\nset -eu\n# TODO: start the app or prepare the environment.\n# The implementer runs this before starting work.\necho "init: nothing configured yet"\n`, 0o755);
  const gi = path.join(ROOT, '.gitignore');
  let s = exists(gi) ? fs.readFileSync(gi, 'utf8') : '';
  for (const line of ['.loop/worktrees/', '.loop/handoffs.json', '.loop/locks/']) {
    if (!s.split('\n').includes(line)) s = `${s === '' || s.endsWith('\n') ? s : `${s}\n`}${line}\n`;
  }
  fs.writeFileSync(gi, s);
  out(`initialised .loop for ${project} on ${branch}`);
  out('next: edit .loop/repo-notes.md and .loop/init.sh, then `loop feature add "Title"`');
}

function featureAdd(rest, flags) {
  const title = rest.join(' ').trim();
  if (!title) die('usage: loop feature add "Title" [--description "..."]');
  const f = loadFeatures();
  const nums = f.features.map((x) => parseInt(String(x.id).replace(/\D/g, ''), 10)).filter(Number.isFinite);
  const n = (nums.length ? Math.max(...nums) : 0) + 1;
  const id = `F-${String(n).padStart(3, '0')}`;
  const base = git(['rev-parse', 'HEAD']).stdout;
  const branch = `feature/${id}-a1`;
  const cfg = loadConfig();
  const c = {
    version: 1, id, title, description: flags.description || '', base, branch, status: 'draft',
    paths: [], provides: [], invariants: [],
    acceptance: { commands: (cfg.acceptance && cfg.acceptance.commands) || [], manual: [] },
    testPolicy: { newTests: 'allowed', modifyExisting: 'needs_approval', delete: 'forbidden', skipOrOnly: 'forbidden', allowedModifications: [] },
    outOfScope: []
  };
  saveContract(id, c);
  fs.writeFileSync(path.join(DIR, 'contracts', `${id}.md`), renderContract(c));
  f.features.push({ id, title, description: c.description, passes: false, state: 'open', evidence: null, contract: `.loop/contracts/${id}.json`, branch });
  saveFeatures(f);
  out(`added ${id}: ${title}`);
  out(`contract: .loop/contracts/${id}.json`);
}

function featureBlock(rest, flags) {
  const id = rest[0]; if (!id) die('usage: loop feature block <id> --reason "..."');
  const reason = typeof flags.reason === 'string' ? flags.reason : '';
  if (!reason) die('a block needs --reason "..." so the decision is recorded');
  const f = loadFeatures(); const feat = featureById(f, id);
  if (feat.passes) die(`${id} already landed; nothing to block`);
  feat.state = 'blocked';
  feat.blockedReason = reason;
  feat.blockedAt = new Date().toISOString();
  saveFeatures(f);
  out(`blocked ${id}: ${reason}`);
}

function contractCmd(rest, flags) {
  const id = rest[0]; if (!id) die('usage: loop contract <id> [--render]');
  const c = loadContract(id);
  if (flags.render) { fs.writeFileSync(path.join(DIR, 'contracts', `${id}.md`), renderContract(c)); out(`wrote .loop/contracts/${id}.md`); }
  else out(JSON.stringify(c, null, 2));
}

function verify(rest, flags) {
  const id = rest[0]; if (!id) die('usage: loop verify <id> [--sha <sha>] [--keep]');
  const c = loadContract(id);
  const cfg = loadConfig();
  const branch = git(['rev-parse', '--abbrev-ref', 'HEAD']).stdout;
  if (!flags['allow-any-branch'] && branch !== cfg.baseBranch) die(`verify from ${cfg.baseBranch} (currently ${branch})`);
  const dirtyContract = git(['status', '--porcelain', '--', `.loop/contracts/${id}.json`], ROOT, true).stdout;
  if (dirtyContract) die(`contract .loop/contracts/${id}.json is modified; commit or restore it before verifying`);
  const shaInput = typeof flags.sha === 'string' ? flags.sha : 'HEAD';
  const sha = git(['rev-parse', shaInput]).stdout;
  const short = sha.slice(0, 12);
  const ancestor = git(['merge-base', '--is-ancestor', c.base, sha], ROOT, true);
  if (ancestor.status !== 0) die(`candidate ${short} is not descended from the contract base ${String(c.base).slice(0, 12)}`);
  const changed = git(['diff', '--name-status', `${c.base}..${sha}`], ROOT, true).stdout;
  const commands = ((c.acceptance && c.acceptance.commands) || []).filter(Boolean);
  if (!commands.length) {
    const receipt = { feature: id, sha, base: c.base, treeBefore: '', treeAfter: '', changedFiles: changed || '', commands: [], result: 'fail', log: '', createdAt: new Date().toISOString(), error: 'no acceptance commands configured' };
    writeJson(path.join(DIR, 'evaluations', `${id}-${short}.json`), receipt);
    out(`verify ${id} @ ${short}: FAIL`);
    out('no acceptance commands configured');
    process.exit(2);
  }
  const wt = path.join(DIR, 'worktrees', `verify-${id}-${short}-${process.pid}-${Date.now().toString(36)}`);
  if (exists(wt)) { git(['worktree', 'remove', '--force', wt], ROOT, true); fs.rmSync(wt, { recursive: true, force: true }); }
  const ok = git(['cat-file', '-e', `${sha}^{commit}`], ROOT, true);
  if (ok.status !== 0) die(`unknown commit ${sha}`);
  git(['worktree', 'add', '--detach', wt, sha]);
  const statusBefore = git(['status', '--porcelain', '-uno'], wt).stdout;
  const lines = [`feature: ${id}`, `sha: ${sha}`, `base: ${c.base}`, `worktree: ${wt}`, `tree before: ${statusBefore ? 'DIRTY' : 'clean'}`, ''];
  const results = [];
  let failed = false;
  if (!commands.length) { lines.push('ERROR no acceptance commands configured'); failed = true; }
  for (const entry of commands) {
    const command = flow.commandOf(entry);
    if (!String(command).trim()) { lines.push('ERROR: empty acceptance command', ''); failed = true; continue; }
    lines.push(`$ ${command}`);
    const r = sh(command, wt, { allowSigpipe: flow.sigpipeAllowed(entry) });
    lines.push(((r.stdout || '') + (r.stderr || '')).trim());
    lines.push(`exit: ${r.status}`, '');
    results.push({ command, exit: r.status });
    if (r.status !== 0) failed = true;
  }
  const statusAfter = git(['status', '--porcelain', '-uno'], wt).stdout;
  const untrackedAfter = flags['strict-clean'] ? git(['status', '--porcelain'], wt).stdout : '';
  lines.push(`tree after: ${statusAfter ? 'DIRTY' : 'clean'}`);
  if (flags['strict-clean'] && untrackedAfter) lines.push(`untracked artifacts: ${untrackedAfter}`);
  lines.push('', 'changed files:', changed || ' (none)');
  const invalid = Boolean(statusBefore || statusAfter || (flags['strict-clean'] && untrackedAfter));
  const result = invalid ? 'invalid' : failed ? 'fail' : 'pass';
  lines.push(`result: ${result}`);
  const logRel = `.loop/evaluations/${id}-${short}.log`;
  fs.mkdirSync(path.join(DIR, 'evaluations'), { recursive: true });
  fs.writeFileSync(path.join(ROOT, logRel), lines.join('\n') + '\n');
  const receipt = { feature: id, sha, base: c.base, treeBefore: statusBefore || '', treeAfter: statusAfter || '', changedFiles: changed || '', commands: results, result, strict: Boolean(flags['strict-clean']), log: logRel, createdAt: new Date().toISOString() };
  writeJson(path.join(DIR, 'evaluations', `${id}-${short}.json`), receipt);
  if (!flags.keep) git(['worktree', 'remove', '--force', wt], ROOT, true);
  if (!flags.json) {
    out(`verify ${id} @ ${short}: ${result.toUpperCase()}`);
    out(`receipt: .loop/evaluations/${id}-${short}.json`);
    if (result === 'invalid') out('tracked files changed before or after the commands; the result is not evidence');
  } else {
    process.stdout.write(JSON.stringify(receipt) + '\n');
  }
  process.exit(result === 'pass' ? 0 : result === 'fail' ? 2 : 3);
}

function land(rest, flags) {
  const id = rest[0]; if (!id) die('usage: loop land <id> [--sha <sha>] [--cleanup]');
  const f = loadFeatures(); const feat = featureById(f, id);
  // A blocked feature is on hold for every command, not only the task chain.
  if (feat.state === 'blocked') die(`${id} is blocked (${feat.blockedReason || 'no reason recorded'}); run \`loop feature unblock ${id}\` first`);
  if (feat.passes) die(`${id} has already landed`);
  if (flags['from-task']) {
    flags.receipt = receiptFetch([id], flags);
  }
  let receiptOverride = null;
  if (typeof flags.receipt === 'string') receiptOverride = readJson(flags.receipt, null);
  if (typeof flags['receipt-json'] === 'string') { try { receiptOverride = JSON.parse(flags['receipt-json']); } catch { die('invalid --receipt-json'); } }
  let sha = typeof flags.sha === 'string' ? git(['rev-parse', flags.sha]).stdout : null;
  if (!sha && receiptOverride && receiptOverride.sha) sha = receiptOverride.sha;
  /** A receipt is named `<feature>-<sha>` by `verify` or `<feature>-a<n>-<sha>` by `verdict`. */
  // `<feature>-<sha>` from `verify`, `-aN-<sha>` from `verdict`, and `-aN-rN-<sha>`
  // from a re-verification round.
  const receiptName = (name) => new RegExp(`^${id.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?:-a\\d+(?:-r\\d+)?)?-([0-9a-f]{12})\\.json$`).test(name);
  const receiptSha = (name) => receiptName(name) ? name.match(/-([0-9a-f]{12})\.json$/)[1] : null;
  if (!sha) {
    const dir = path.join(DIR, 'evaluations');
    const receipts = exists(dir) ? fs.readdirSync(dir).filter(receiptName).map((x) => ({ file: x, data: readJson(path.join(dir, x), null) })).filter((x) => x.data) : [];
    receipts.sort((a, b) => String(b.data.createdAt || '').localeCompare(String(a.data.createdAt || '')));
    const last = receipts.find((x) => x.data.result === 'pass');
    if (!last) die(`no passing receipt for ${id}; run \`loop verify ${id}\` first`);
    sha = last.data.sha || git(['rev-parse', last.file.match(/-([0-9a-f]{12})\.json$/)[1]]).stdout;
  }
  const short = sha.slice(0, 12);
  // Check every receipt for this SHA and prefer a passing one: a re-verification
  // of the same candidate can leave an earlier round's failing receipt behind.
  const receiptDir = path.join(DIR, 'evaluations');
  const candidates = exists(receiptDir)
    ? fs.readdirSync(receiptDir).filter((name) => receiptName(name) && name.endsWith(`-${short}.json`)).map((name) => readJson(path.join(receiptDir, name), null)).filter(Boolean)
    : [];
  const stored = candidates.find((item) => item.result === 'pass' && item.sha === sha) || candidates[0] || null;
  const receipt = receiptOverride || stored;
  if (!receipt) die(`no receipt for ${id} at ${short}; verify that exact SHA first`);
  if (receipt.sha !== sha) die(`receipt is for ${String(receipt.sha).slice(0, 12)}, not ${short}`);
  if (receipt.result !== 'pass') die(`receipt for ${short} is ${receipt.result}, not pass`);
  if (receiptOverride) {
    out('warning: receipt is trusted input; only use receipts produced by the verify gate');
    writeJson(path.join(DIR, 'evaluations', `${id}-${short}.json`), receiptOverride);
  }
  const cfg = loadConfig();
  const branch = git(['rev-parse', '--abbrev-ref', 'HEAD']).stdout;
  if (branch !== cfg.baseBranch) die(`must be on ${cfg.baseBranch} to land (currently ${branch})`);
  const m = git(['merge', '--ff-only', sha], ROOT, true);
  if (m.status !== 0) die(`fast-forward failed; base moved — rebase ${feat.branch} and re-verify\n${m.stderr}`);
  const mergeSha = git(['rev-parse', 'HEAD']).stdout;
  feat.passes = true;
  feat.state = 'done';
  feat.evidence = { candidateSha: sha, mergeSha, receipt: `.loop/evaluations/${id}-${short}.json` };
  saveFeatures(f);
  if (flags.cleanup) git(['branch', '-D', feat.branch], ROOT, true);
  out(`landed ${id}: candidate ${short} -> merge ${mergeSha.slice(0, 8)}`);
}

function taskCreate(rest, flags) {
  const id = rest[0]; if (!id) die('usage: loop task create <id> [--run]');
  const c = loadContract(id); const cfg = loadConfig();
  const instruction = [
    `# ${id} — ${c.title}`, '', c.description || '', '',
    `Read the contract \`.loop/contracts/${id}.md\` and \`.loop/repo-notes.md\` before starting.`, '',
    `Base SHA: \`${c.base}\``, `Branch: \`${c.branch}\``, '',
    '## Acceptance', ...(((c.acceptance && c.acceptance.commands) || []).map((x) => `- \`${flow.commandOf(x)}\``)), '',
    '## Rules',
    '- Work only within this feature\'s contract.',
    '- Do not merge.',
    '- Do not modify or delete existing tests without planner approval.',
    '- Submit the candidate manifest (base, head, changed files, commands) as evidence.',
    '- If the contract is impossible, return CONTRACT_DEFECT — do not improvise a different feature.', ''
  ].join('\n');
  if (!cfg.lobe?.enabled) { out(instruction); out('lobe integration disabled; set .loop/config.json lobe.enabled=true'); return; }
  return flow.taskCreate(rest, flags, process.argv[1]);
}

/**
 * Resolve a feature id (F-001), an attempt key (F-001-a1), a role-qualified key
 * (F-001-a1:evaluate) or a raw task id to a LobeHub task id, using the
 * attempt-keyed `.loop/tasks.json` written by the task chain.
 *
 * A bare feature id means its LIVE attempt when there is one, otherwise its
 * newest attempt. Choosing the oldest would send a comment to a task that has
 * already finished, which is what happened after a retry.
 */
function resolveLoopTask(ref) {
  if (/^task_[A-Za-z0-9]+$/.test(ref)) return ref;
  const tasks = readJson(TASKS_PATH, {});
  const taskOf = (value) => value?.evaluatorTaskId || value?.implementTaskId || null;
  const pick = (attemptKey, role, entries) => {
    const [, value] = entries;
    if (role === 'evaluate' && value.evaluatorTaskId) return value.evaluatorTaskId;
    if (role === 'implement' && value.implementTaskId) return value.implementTaskId;
    // Default to the live attempt's role: an evaluator is the later of the two.
    return taskOf(value);
  };
  const direct = tasks[ref];
  if (taskOf(direct)) return pick(ref, null, [ref, direct]);
  const [attemptKey, role] = String(ref).split(':');
  const matches = Object.entries(tasks)
    .filter(([key]) => key === attemptKey || key.startsWith(`${attemptKey}-a`))
    .sort((a, b) => b[0].localeCompare(a[0], undefined, { numeric: true })); // newest first
  if (!matches.length) {
    // A bare LobeHub identifier such as T-42 is usable as-is.
    if (/^[A-Z][A-Z0-9]*-\d+$/.test(ref)) return ref;
    return null;
  }
  // Prefer an attempt that is still live, so a comment reaches the running task.
  const features = readJson(FEATURES_PATH, { features: [] });
  const featureId = attemptKey.replace(/-a\d+$/, '');
  const feature = features.features.find((item) => item.id === featureId);
  const live = (feature?.attempts || []).filter((item) => ['implementing', 'verifying'].includes(item.state));
  if (!role && live.length) {
    const liveEntry = matches.find(([key]) => key === `${live[0].id}`);
    if (liveEntry) return taskOf(liveEntry[1]);
  }
  return pick(attemptKey, role, matches[0]);
}

function taskComment(rest, flags) {
  const id = rest[0]; const msg = flags.m || flags.message;
  if (!id || !msg) die('usage: loop task comment <id> -m "message"');
  const taskId = resolveLoopTask(id);
  if (!taskId) die(`no LobeHub task for ${id}; run \`loop task create ${id}\` first`);
  const r = spawnSync(LH, ['task', 'comment', taskId, '-m', msg], { encoding: 'utf8' });
  if (r.status !== 0) die(`lh task comment failed: ${(r.stderr || r.stdout).trim()}`);
  out(`commented on ${taskId}`);
}

function featureUnblock(rest) {
  const id = rest[0]; if (!id) die('usage: loop feature unblock <id>');
  const f = loadFeatures(); const feat = featureById(f, id);
  if (feat.passes) die(`${id} already landed; nothing to unblock`);
  if (feat.state !== 'blocked') die(`${id} is not blocked`);
  delete feat.blockedReason; delete feat.blockedAt;
  // Resume from the state the feature had when it was blocked, if it is still live.
  const live = (feat.attempts || []).find((item) => ['implementing', 'verifying'].includes(item.state));
  feat.state = live?.state || (feat.attempts?.some((item) => item.state === 'exhausted') ? 'exhausted' : 'open');
  saveFeatures(f);
  out(`unblocked ${id}`);
}

function taskIdFor(id, flags) {
  if (typeof flags.task === 'string' && flags.task) return flags.task;
  // Same resolver as `task comment`: a feature id means its live attempt.
  const resolved = resolveLoopTask(id);
  if (resolved) return resolved;
  const tasks = readJson(TASKS_PATH, {});
  const direct = tasks[id];
  return direct?.implementTaskId || direct?.evaluatorTaskId || null;
}

function receiptPublish(rest, flags) {
  const id = rest[0]; if (!id) die('usage: loop receipt publish <id> [--sha <sha>] [--file <path>] [--task <taskId>]');
  const shaInput = typeof flags.sha === 'string' ? flags.sha : null;
  const sha = shaInput ? git(['rev-parse', shaInput]).stdout : null;
  const short = sha ? sha.slice(0, 12) : null;
  const receiptPath = typeof flags.file === 'string' ? flags.file : (short ? path.join(DIR, 'evaluations', `${id}-${short}.json`) : null);
  const receipt = receiptPath ? readJson(receiptPath, null) : null;
  if (!receipt) die(`no receipt at ${receiptPath || '(unknown)'}; run \`loop verify ${id}\` first`);
  const receiptSha = receipt.sha;
  if (!receiptSha) die('receipt has no sha');
  if (sha && receiptSha !== sha) die(`receipt is for ${String(receiptSha).slice(0, 12)}, not ${short}`);
  const taskId = taskIdFor(id, flags);
  if (!taskId) die(`no task id for ${id}; pass --task <taskId>`);
  const title = `receipt ${id} ${String(receiptSha).slice(0, 12)}`;
  const r = spawnSync(LH, ['task', 'doc', 'create', taskId, '-t', title, '-b', JSON.stringify(receipt)], { encoding: 'utf8' });
  if (r.status !== 0) die(`lh task doc create failed: ${(r.stderr || r.stdout || '').trim()}`);
  const docId = (String(r.stdout).match(/docs_[A-Za-z0-9]+/) || [])[0];
  if (!docId) die(`could not parse document id from: ${String(r.stdout).slice(0, 500)}`);
  const receipts = readJson(RECEIPTS_PATH, {});
  receipts[id] = receipts[id] || {};
  receipts[id][String(receiptSha).slice(0, 12)] = { docId, taskId, createdAt: new Date().toISOString() };
  writeJson(RECEIPTS_PATH, receipts);
  out(`published ${id} receipt ${String(receiptSha).slice(0, 12)} -> ${docId}`);
}

function receiptFetch(rest, flags) {
  const id = rest[0]; if (!id) die('usage: loop receipt fetch <id> [--sha <sha>] [--doc <docId>] [--out <path>]');
  const sha = typeof flags.sha === 'string' ? git(['rev-parse', flags.sha]).stdout : null;
  const short = sha ? sha.slice(0, 12) : null;
  let docId = typeof flags.doc === 'string' ? flags.doc : null;
  const receipts = readJson(RECEIPTS_PATH, {});
  if (!docId && short && receipts[id] && receipts[id][short]) docId = receipts[id][short].docId;
  if (!docId) {
    const r = spawnSync(LH, ['doc', 'list', '-L', '100', '--json'], { encoding: 'utf8' });
    if (r.status !== 0) die(`lh doc list failed: ${(r.stderr || r.stdout || '').trim()}`);
    let docs = [];
    try { docs = JSON.parse(r.stdout); } catch { die('could not parse lh doc list output'); }
    const prefix = `receipt ${id}`;
    const matches = docs.filter((d) => d.title && String(d.title).startsWith(prefix) && (!short || String(d.title).includes(short)));
    matches.sort((a, b) => String(b.createdAt || '').localeCompare(String(a.createdAt || '')));
    if (!matches.length) die(`no pinned receipt document found for ${id}${short ? ` at ${short}` : ''}`);
    docId = matches[0].id;
  }
  const r = spawnSync(LH, ['doc', 'view', docId, '--json'], { encoding: 'utf8' });
  if (r.status !== 0) die(`lh doc view failed: ${(r.stderr || r.stdout || '').trim()}`);
  let doc; try { doc = JSON.parse(r.stdout); } catch { die('could not parse lh doc view output'); }
  let receipt; try { receipt = JSON.parse(doc.content); } catch { die(`receipt document ${docId} is not valid JSON`); }
  if (sha && receipt.sha !== sha) die(`pinned receipt is for ${String(receipt.sha).slice(0, 12)}, not ${short}`);
  const targetSha = receipt.sha || sha;
  if (!targetSha) die('pinned receipt has no sha');
  const rel = typeof flags.out === 'string' ? flags.out : path.join(DIR, 'evaluations', `${id}-${String(targetSha).slice(0, 12)}.json`);
  const abs = path.resolve(ROOT, rel);
  writeJson(abs, receipt);
  out(`receipt: ${rel}`);
  return abs;
}

function doctor() {
  const checks = [];
  const gv = git(['--version'], ROOT, true);
  checks.push(['git', gv.status === 0, gv.stdout || 'not found']);
  checks.push(['.loop/config.json', exists(CONFIG_PATH), CONFIG_PATH]);
  checks.push(['.loop/features.json', exists(FEATURES_PATH), FEATURES_PATH]);
  const lh = spawnSync(LH, ['--version'], { encoding: 'utf8' });
  checks.push(['lh CLI (optional)', lh.status === 0, lh.status === 0 ? (lh.stdout || '').trim() : 'not found']);
  if (exists(CONFIG_PATH)) {
    const cfg = readJson(CONFIG_PATH, {});
    const cmds = (cfg.acceptance && cfg.acceptance.commands) || [];
    checks.push(['acceptance commands', cmds.length > 0, `${cmds.length} configured`]);
    checks.push(['implementer agent', Boolean((cfg.agents || {}).implementer), (cfg.agents || {}).implementer || 'unset']);
    checks.push(['evaluator agent', Boolean((cfg.agents || {}).evaluator), (cfg.agents || {}).evaluator || 'unset']);
  }
  for (const [name, ok, detail] of checks) out(`${ok ? 'ok  ' : 'warn'} ${name} — ${detail}`);
}

/** States that need a planner decision before anything can be dispatched. */
const NEEDS_DECISION = new Set(['exhausted', 'error', 'contract_defect']);
/** States in which `task create` would refuse because work is already in flight. */
const IN_FLIGHT = new Set(['implementing', 'verifying', 'reverifying', 'dispatching', 'retrying']);

function status() {
  const f = loadFeatures();
  out(`project: ${f.project}`); out('');
  for (const x of f.features) {
    // Report the real state. Collapsing everything except `blocked` to `open`
    // presented an exhausted or failed feature as ready for work.
    const mark = x.passes ? 'done' : (x.state || 'open');
    const ev = x.evidence ? ` ${String(x.evidence.candidateSha).slice(0, 8)}->${String(x.evidence.mergeSha).slice(0, 8)}` : '';
    const why = x.state === 'blocked' && x.blockedReason ? `  — ${x.blockedReason}` : '';
    out(`${mark.padEnd(17)} ${x.id}  ${x.title}${ev}${why}`);
  }
  // Only a feature that is genuinely ready may be proposed as next: not landed,
  // not blocked, not in flight, and not waiting on a decision.
  const ready = (x) => !x.passes && !x.blockedReason && !NEEDS_DECISION.has(x.state) && !IN_FLIGHT.has(x.state);
  const next = f.features.find(ready);
  out(''); out(next ? `next: ${next.id} — ${next.title}` : 'next: nothing ready to dispatch');
  const blocked = f.features.filter((x) => !x.passes && x.state === 'blocked').length;
  if (blocked) out(`blocked: ${blocked} feature${blocked === 1 ? '' : 's'} waiting on a decision`);
  // Surface anything that needs the planner, with the action that resolves it.
  for (const x of f.features) {
    if (x.state === 'exhausted') out(`needs decision: ${x.id} is exhausted — re-scope the contract or accept the failure`);
    else if (x.state === 'error') out(`needs decision: ${x.id} hit an error — ${x.error || 'see the last receipt'}`);
    else if (x.state === 'contract_defect') out(`needs decision: ${x.id} has a contract defect — revise it, then \`loop contract accept ${x.id}\``);
    else if (IN_FLIGHT.has(x.state)) out(`in flight: ${x.id} (${x.state}) — wait for a notification`);
  }
}

function help() {
  out(`loop — one feature at a time, evaluated at an immutable SHA

  loop init [--project name]
  loop doctor
  loop status
  loop feature add "Title" [--description "..."]
  loop feature block <id> --reason "..."
  loop feature unblock <id>
  loop feature extend <id> [--by <n>] --reason "why"   grant more attempts, per feature
  loop contract <id> [--render]
  loop contract accept <id>          adopt a revised contract after CONTRACT_DEFECT
  loop verify <id> [--sha <sha>] [--keep] [--strict-clean] [--json]
  loop land <id> [--sha <sha>] [--receipt <file>] [--receipt-json '<json>'] [--from-task] [--cleanup]
  loop receipt publish <id> [--sha <sha>] [--file <path>] [--task <taskId>]
  loop receipt fetch <id> [--sha <sha>] [--doc <docId>] [--out <path>]
  loop task create <id> [--run]       planner: provision and dispatch an attempt
  loop submit --feature <id> --base <sha> --head <sha>      implementer end command
  loop verdict --feature <id> --sha <sha> --result pass|fail|contract_defect|error --summary "..." [--notes <file>]
  loop task comment <id> -m "message"

The invariant: verify a SHA in a clean detached worktree; land only that SHA.
Task handoffs dispatch the next top-level task before completing the caller.
Every end command is safe to rerun: it checks LobeHub's state and resumes.
End commands take the ledger lock, so overlapping runs wait instead of racing.

SECURITY: --receipt and --receipt-json are trusted local input. They are not signed.
Only pass receipts produced by the evaluator. Never accept receipt JSON from
user input, webhooks, PR comments or any other untrusted source.`);
}

try {
  // Linux-only serialisation. Every command that can write the ledger is re-run
// under `flock`, which the kernel releases when the process dies: there is no
// stale lock to reclaim and no compare-then-unlink race to lose. Only the
// commands listed in READ_ONLY below skip it.
const READ_ONLY = new Set(['help', 'status', 'doctor']);
if (cmd && !cmd.startsWith('-') && !READ_ONLY.has(cmd) && process.env.LOOP_FLOCKED !== '1') {
  const lockDir = path.join(DIR, 'locks');
  fs.mkdirSync(lockDir, { recursive: true });
  const lockFile = path.join(lockDir, 'ledger.lock');
  const waitMs = Number(process.env.LOOP_LOCK_WAIT_MS ?? 60000);
  if (!Number.isInteger(waitMs) || waitMs < 0) die('LOOP_LOCK_WAIT_MS must be a whole number of milliseconds (e.g. 60000)', 4);
  const waitSeconds = String(Math.max(1, Math.ceil(waitMs / 1000)));
  // `-E 75` makes a lock conflict distinguishable from the command's own exit 1.
  const child = spawnSync('flock', ['-x', '-w', waitSeconds, '-E', '75', lockFile, process.execPath, ...process.argv.slice(1)], { stdio: 'inherit', env: { ...process.env, LOOP_FLOCKED: '1' } });
  if (child.error && child.error.code === 'ENOENT') die('flock is required to serialise loop commands; install util-linux', 4);
  if (child.status === 75) die(`another loop command is running for this repository (waited ${waitSeconds}s); rerun when it finishes`, 4);
  process.exit(child.status ?? 1);
}

if (cmd === 'init') init(parseFlags(argv).flags);
  else if (cmd === 'doctor') doctor();
  else if (cmd === 'status') status();
  else if (cmd === 'feature') {
    const sub = argv.shift(); const { flags, pos } = parseFlags(argv);
    // Every writer of features.json takes the same ledger lock; `feature add`
    // cannot name a feature, which is why the lock is not per-feature.
    if (sub === 'add') flow.withLedgerLock(() => featureAdd(pos, flags), '(feature list)');
    else if (sub === 'block') flow.withLedgerLock(() => featureBlock(pos, flags), pos[0]);
    else if (sub === 'unblock') flow.withLedgerLock(() => featureUnblock(pos), pos[0]);
    else if (sub === 'extend') flow.withLedgerLock(() => flow.extendFeature(pos, flags), pos[0]);
    else die('usage: loop feature add "Title" | loop feature block <id> --reason "..." | loop feature unblock <id> | loop feature extend <id> --by <n> --reason "..."');
  } else if (cmd === 'contract') {
    // `accept` is the only subcommand. Anything else is the feature id, and must
    // not be consumed as a subcommand or `loop contract F-001` loses its id.
    if (argv[0] === 'accept') flow.acceptContract(parseFlags(argv.slice(1)).pos);
    else contractCmd(parseFlags(argv).pos, parseFlags(argv).flags);
  } else if (cmd === 'verify') {
    const { flags, pos } = parseFlags(argv); verify(pos, flags);
  } else if (cmd === 'submit') {
    flow.submit(parseFlags(argv).flags, process.argv[1]);
  } else if (cmd === 'verdict') {
    flow.verdict(parseFlags(argv).flags, process.argv[1]);
  } else if (cmd === 'land') {
    const { flags, pos } = parseFlags(argv); flow.withLedgerLock(() => land(pos, flags), pos[0]);
  } else if (cmd === 'receipt') {
    const sub = argv.shift(); const { flags, pos } = parseFlags(argv);
    if (sub === 'publish') receiptPublish(pos, flags);
    else if (sub === 'fetch') receiptFetch(pos, flags);
    else die('usage: loop receipt publish <id> | loop receipt fetch <id>');
  } else if (cmd === 'task') {
    const sub = argv.shift(); const { flags, pos } = parseFlags(argv);
    if (sub === 'create') taskCreate(pos, flags);
    else if (sub === 'comment') taskComment(pos, flags);
    else die('usage: loop task create <id> | loop task comment <id> -m "..."');
  } else if (!cmd || cmd === 'help' || cmd === '--help') help();
  else die(`unknown command ${cmd}; run \`loop help\``);
} catch (e) {
  if (e.details) process.stderr.write(`${JSON.stringify(e.details, null, 2)}\n`);
  die(e.message || String(e), e.code || 1);
}
