#!/usr/bin/env bash
# Lint and type gate for one candidate, run by `loop verdict`.
#
# WHY THIS EXISTS
# `loop verdict` runs acceptance commands in a bare detached worktree with no
# node_modules. Bun then walks up and borrows the MAIN checkout's, whose
# workspace packages are at main, not at the candidate. Lint cannot find its
# tools there, and type-check compares two different schemas and reports
# hundreds of errors that belong to neither tree.
#
# So both checks run in the ATTEMPT worktree, which holds a real dependency
# install whose workspace links point at its own packages, and that worktree is
# made to prove it IS the candidate before anything it says is trusted.
#
# FAILS CLOSED. Any of these is an error, never a pass:
#   - no attempt worktree whose HEAD is exactly the candidate SHA
#   - that worktree has tracked changes, or its tree differs from the commit
#   - @lobechat/database resolves outside that worktree
#   - a check could not run at all
#
# Usage: gates.sh <feature-id> <candidate-sha|-> <ere-naming-feature-paths> <lint paths...>
#   candidate-sha `-` means: verify HEAD of the worktree this runs in.
set -uo pipefail

# A `candidate-sha` argument names the commit directly. With `-` the gate uses
# HEAD of the tree it is running in: that is the verifier's detached worktree,
# which `loop verdict` checks out at the candidate, so the gate judges exactly
# the commit under verification and no other.
feature="${1:-}"; sha="${2:-}"; pattern="${3:-}"; shift 3 2>/dev/null || true

die() { echo "gates: $*" >&2; exit 1; }
[ -n "$feature" ] && [ -n "$sha" ] && [ -n "$pattern" ] && [ $# -gt 0 ] \
  || die 'usage: gates.sh <feature-id> <candidate-sha|-> <ere> <lint paths...>'
if [ "$sha" = "-" ]; then
  sha="$(git rev-parse --verify -q HEAD)" || die 'cannot read HEAD of this worktree'
fi

# Locate the MAIN checkout exactly as the loop kit does. The verify worktree
# carries its own committed, stale copy of .loop, so a walk-up would stop too
# early; --git-common-dir resolves to the main .git in any worktree.
common="$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null)" \
  || die 'cannot locate the git common dir'
case "$common" in
  */.git) main="$(dirname "$common")" ;;
  *) main="$(cd "$common/.." && pwd)" ;;
esac
ledger="$main/.loop/features.json"
# Test hook only: lets the gate's own negative tests point at a copied ledger.
# The loop never sets this, so in verification it is always the real ledger.
[ -n "${GATES_LEDGER:-}" ] && ledger="$GATES_LEDGER"
[ -f "$ledger" ] || die "no ledger at $ledger"

# Candidate commit's tree, from the shared object database.
commit_tree="$(git rev-parse --verify -q "${sha}^{tree}")" || die "cannot read commit $sha"

# Every attempt worktree recorded for this feature whose HEAD is EXACTLY the
# candidate. An ancestor would type-check an older tree, so it is not accepted.
found=""
while IFS= read -r entry; do
  [ -n "$entry" ] && [ -d "$entry" ] || continue
  [ "$(git -C "$entry" rev-parse HEAD 2>/dev/null)" = "$sha" ] || continue
  found="$found"$'\n'"$entry"
done < <(node -e "
  const fs = require('fs');
  const f = (JSON.parse(fs.readFileSync(process.argv[1], 'utf8')).features || []).find((x) => x.id === process.argv[2]);
  if (f) for (const a of f.attempts || []) if (a.worktree) console.log(a.worktree);
" "$ledger" "$feature")
# `found` starts with a newline, so skip empty lines rather than taking line 1.
count="$(printf '%s\n' "$found" | grep -c . || true)"
[ "$count" -ge 1 ] || die "no attempt worktree for $feature is at $sha"
worktree="$(printf '%s\n' "$found" | grep -m 1 .)"
[ -n "$worktree" ] && [ -d "$worktree/node_modules" ] \
  || die "attempt worktree '${worktree:-none}' has no node_modules; run the install there first"

# The dependency tree must be the worktree's own, never the main checkout's.
db_link="$(readlink -f "$worktree/node_modules/@lobechat/database" 2>/dev/null)" \
  || die "no @lobechat/database link in $worktree"
case "$db_link" in
  "$worktree"/packages/database) ;;
  *) die "@lobechat/database resolves outside the attempt worktree: $db_link" ;;
esac

# Prove the tracked tree is the candidate: an uncommitted edit would otherwise
# be checked and reported as the candidate's result.
dirty="$(git -C "$worktree" status --porcelain -uno)"
[ -z "$dirty" ] || die "attempt worktree has tracked changes:"$'\n'"$dirty"
index_tree="$(git -C "$worktree" write-tree 2>/dev/null)" || die "cannot read the index tree of $worktree"
[ "$index_tree" = "$commit_tree" ] \
  || die "attempt worktree tree $index_tree is not the candidate tree $commit_tree"

echo "gates: checking $sha in $worktree"

# ---- lint -------------------------------------------------------------------
# `bun run check --lint` AUTOFIXES. It must never leave the candidate edited:
# the tree was proven identical to the commit above, and a second run of this
# gate on the same candidate (a re-verification) would then fail that proof.
# So if lint changed anything, that is a failure with a next step, and the edit
# is undone so the worktree still matches the commit.
status=0
(cd "$worktree" && bun run check "$@" --lint) || status=$?
[ "$status" = 0 ] || die "lint exited $status"
fixed="$(git -C "$worktree" status --porcelain -uno)"
if [ -n "$fixed" ]; then
  git -C "$worktree" checkout -- . 2>/dev/null
  die "lint rewrote files, so the candidate is not formatted as the repo requires:"$'\n'"$fixed"$'\n'"Run \`bun run check <these files> --lint\` in the attempt worktree, commit the result, and submit again."
fi
echo "gates: lint clean"

# ---- type-check -------------------------------------------------------------
# tsrs exits 2 when it reports any error. main carries a pre-existing baseline
# unrelated to any one feature, so a non-zero exit alone is not a failure; the
# gate is whether an error names THIS feature's files.
log="$(mktemp -t "${feature}-typecheck.XXXXXX")"
trap 'rm -f "$log"' EXIT
status=0
(cd "$worktree" && bun run type-check) >"$log" 2>&1 || status=$?
if [ "$status" != 0 ] && [ "$status" != 2 ]; then
  tail -n 40 "$log" >&2
  die "type-check did not run (exit $status)"
fi
if [ "$status" != 0 ] && ! grep -q ': error TS' "$log"; then
  tail -n 40 "$log" >&2
  die "type-check exited $status without reporting an error"
fi
total="$(grep -c ': error TS' "$log" || true)"
hits="$(grep -E "$pattern" "$log" || true)"
echo "gates: type-check exit $status; $total errors in total; $(printf '%s' "$hits" | grep -c . || true) naming this feature's files"
if [ -n "$hits" ]; then
  echo "gates: errors naming this feature's files:" >&2
  printf '%s\n' "$hits" | cut -c1-400 >&2
  exit 1
fi
echo "gates: pass"
exit 0
