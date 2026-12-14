#!/usr/bin/env bash
set -euo pipefail
KIT="$(cd "$(dirname "$0")/.." && pwd)"
LOOP="node $KIT/bin/loop.mjs"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
cd "$TMP"
git init -q
git config user.email loop@example.com
git config user.name Loop
echo "# demo" > README.md
git add README.md
git commit -qm init

$LOOP init --project demo
BASE=$(python3 -c "import json; print(json.load(open('.loop/config.json'))['baseBranch'])")

# F-001: passing acceptance
$LOOP feature add "Say hello" --description "A trivial feature."
python3 - <<'PY'
import json
p='.loop/contracts/F-001.json'
c=json.load(open(p))
c['acceptance']['commands']=['node -e "process.exit(0)"']
json.dump(c,open(p,'w'),indent=2)
PY
git add .loop && git commit -qm 'contract F-001'
git checkout -q -b feature/F-001
echo hello > hello.txt
git add hello.txt
git commit -qm "add hello"
SHA1=$(git rev-parse HEAD)
git checkout -q "$BASE"
$LOOP verify F-001 --sha "$SHA1"
$LOOP land F-001 --sha "$SHA1"
python3 - <<'PY'
import json
f=json.load(open('.loop/features.json'))
x=[x for x in f['features'] if x['id']=='F-001'][0]
assert x['passes'] is True, x
assert x['evidence']['candidateSha'], x
print('F-001 landed ok')
PY

# F-002: failing acceptance exits 2
$LOOP feature add "Fail check"
python3 - <<'PY'
import json
p='.loop/contracts/F-002.json'
c=json.load(open(p))
c['acceptance']['commands']=['node -e "process.exit(1)"']
json.dump(c,open(p,'w'),indent=2)
PY
git add .loop && git commit -qm 'contract F-002'
git checkout -q -b feature/F-002
echo x > x.txt
git add x.txt
git commit -qm "add x"
SHA2=$(git rev-parse HEAD)
git checkout -q "$BASE"
set +e
$LOOP verify F-002 --sha "$SHA2"
RC=$?
set -e
[ "$RC" -eq 2 ] || { echo "expected fail exit 2, got $RC"; exit 1; }

# F-003: test writes to the tree, so the result is INVALID (3)
$LOOP feature add "Dirty check"
python3 - <<'PY'
import json
p='.loop/contracts/F-003.json'
c=json.load(open(p))
c['acceptance']['commands']=['touch dirty.txt']
json.dump(c,open(p,'w'),indent=2)
PY
git add .loop && git commit -qm 'contract F-003'
git checkout -q -b feature/F-003
echo y > y.txt
git add y.txt
git commit -qm "add y"
SHA3=$(git rev-parse HEAD)
git checkout -q "$BASE"
set +e
$LOOP verify F-003 --sha "$SHA3" --strict-clean
RC=$?
set -e
[ "$RC" -eq 3 ] || { echo "expected invalid exit 3, got $RC"; exit 1; }

# F-004: receipt transport via --json + --receipt
$LOOP feature add "Receipt transport"
python3 - <<'PY2'
import json
p='.loop/contracts/F-004.json'
c=json.load(open(p))
c['acceptance']['commands']=['node -e "process.exit(0)"']
json.dump(c,open(p,'w'),indent=2)
PY2
git add .loop && git commit -qm 'contract F-004'
git checkout -q -b feature/F-004
echo z > z.txt
git add z.txt
git commit -qm "add z"
SHA4=$(git rev-parse HEAD)
git checkout -q "$BASE"
$LOOP verify F-004 --sha "$SHA4" --json > /tmp/receipt4.json
rm -f .loop/evaluations/F-004-*.json
$LOOP land F-004 --sha "$SHA4" --receipt /tmp/receipt4.json
python3 - <<'PY3'
import json
f=json.load(open('.loop/features.json'))
x=[x for x in f['features'] if x['id']=='F-004'][0]
assert x['passes'] is True, x
print('F-004 receipt transport ok')
PY3

$LOOP status
echo "SMOKE PASS"
