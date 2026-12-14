#!/usr/bin/env bash
# Give a fresh attempt worktree the same dependency tree as the main checkout,
# by reflink copy, so the lint/type gate can run there without a new install.
#
# Why not `bun install`: no lockfile is tracked, so an install re-resolves from
# the registry and can produce a different tree from the one being verified.
# A copy of main's tree is the tree the fix was developed against.
#
# usage: link-deps.sh <main-checkout> <attempt-worktree>
# Both paths must be absolute. Refuses unless the target is under .loop/worktrees.
set -euo pipefail

M="${1:?main checkout}"
W="${2:?attempt worktree}"
case "$W" in
  */.loop/worktrees/*) ;;
  *) echo "refusing: '$W' is not under .loop/worktrees" >&2; exit 2 ;;
esac
[ -d "$M/node_modules" ] || { echo "no node_modules in $M" >&2; exit 2; }
[ -d "$W" ] || { echo "no such worktree: $W" >&2; exit 2; }
[ -e "$W/node_modules" ] && { echo "$W already has a node_modules; remove it first if that is intended" >&2; exit 2; }

# 1. the root tree. cp -a into a path that does not exist yet copies it AS that
#    path; an existing target would nest it one level deeper.
cp -a --reflink=auto "$M/node_modules" "$W/node_modules"

# 2. the per-package trees. They live beside the source (packages/x/node_modules),
#    not inside the root node_modules.
n=0
while IFS= read -r rel; do
  mkdir -p "$W/$(dirname "$rel")"
  cp -a --reflink=auto "$M/$rel" "$W/$rel"
  n=$((n + 1))
done < <(cd "$M" && find packages apps e2e -maxdepth 5 -name node_modules -type d -not -path '*/node_modules/*' | sort)

# 3. prove the copy is the worktree's own: workspace links must resolve inside it.
db="$(readlink -f "$W/node_modules/@lobechat/database")"
case "$db" in
  "$W"/packages/database) ;;
  *) echo "@lobechat/database resolves outside the worktree: $db" >&2; exit 1 ;;
esac
if git -C "$W" status --porcelain -uno | grep -q .; then
  echo "the copy dirtied tracked files:" >&2
  git -C "$W" status --porcelain -uno >&2
  exit 1
fi
echo "copied root tree and $n package trees into $W"
