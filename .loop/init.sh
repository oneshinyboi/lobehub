#!/usr/bin/env sh
set -eu
# Attempt worktrees live under .loop/worktrees/, inside the repository, so the
# root node_modules is visible from them. Only install when it is missing.
if [ ! -d node_modules ]; then
  echo "init: installing dependencies"
  bun install
else
  echo "init: dependencies present"
fi
