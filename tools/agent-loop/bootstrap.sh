#!/usr/bin/env sh
set -eu

# Usage:
#   sh bootstrap.sh [target-repo] --project <name> \
#     [--planner agt_...] [--implementer agt_...] [--evaluator agt_...]
#
# Vendors the kit at tools/agent-loop, runs `loop init`, and writes the
# three agent ids into .loop/config.json. Safe to re-run.

TARGET="${1:-.}"
if [ "$#" -gt 0 ]; then shift; fi

PROJECT=""
PLANNER=""
IMPLEMENTER=""
EVALUATOR=""

while [ "$#" -gt 0 ]; do
  case "$1" in
    --project) PROJECT="${2:-}"; shift 2 ;;
    --planner) PLANNER="${2:-}"; shift 2 ;;
    --implementer) IMPLEMENTER="${2:-}"; shift 2 ;;
    --evaluator) EVALUATOR="${2:-}"; shift 2 ;;
    -h|--help) sed -n '2,9p' "$0"; exit 0 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

TARGET="$(cd "$TARGET" && pwd)"
[ -d "$TARGET/.git" ] || { echo "not a git repository: $TARGET" >&2; exit 1; }
[ -n "$PROJECT" ] || PROJECT="$(basename "$TARGET")"

SRC="$(cd "$(dirname "$0")" && pwd)"
DEST="$TARGET/tools/agent-loop"

if [ "$SRC" != "$DEST" ]; then
  mkdir -p "$DEST"
  (cd "$SRC" && tar cf - --exclude=.git --exclude=.loop/worktrees .) | (cd "$DEST" && tar xf -)
fi

if [ ! -d "$TARGET/.loop" ]; then
  node "$DEST/bin/loop.mjs" init --project "$PROJECT"
else
  echo "found existing .loop/; leaving it untouched"
fi

node - "$TARGET/.loop/config.json" "$PLANNER" "$IMPLEMENTER" "$EVALUATOR" <<'NODE'
const fs = require('fs');
const [file, planner, implementer, evaluator] = process.argv.slice(2);
const topic = process.env.LOBEHUB_TOPIC_ID || process.env.LOBEHUB_PROCESS_TOPIC || '';
const cfg = JSON.parse(fs.readFileSync(file, 'utf8'));
cfg.agents = cfg.agents || {};
if (planner) cfg.agents.planner = planner;
if (implementer) cfg.agents.implementer = implementer;
if (evaluator) cfg.agents.evaluator = evaluator;
cfg.lobe = cfg.lobe || { enabled: true, originAgent: '', originTopic: '' };
cfg.lobe.enabled = true;
if (planner) cfg.lobe.originAgent = planner;
if (topic) cfg.lobe.originTopic = topic;
fs.writeFileSync(file, JSON.stringify(cfg, null, 2) + '\n');
NODE

echo "bootstrap complete: $DEST"
echo "next: edit .loop/spec.md, .loop/repo-notes.md and .loop/init.sh, then ask the Loop Planner to add the first feature."
