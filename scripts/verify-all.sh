#!/usr/bin/env bash
# Full verification against a running server on :8090.
set -euo pipefail
cd "$(dirname "$0")/.."

echo "== build =="
go build ./...
go build -o hris.exe ./cmd/hris

echo "== health =="
curl -sf http://127.0.0.1:8090/api/health >/dev/null || {
  echo "server not running on :8090"; exit 1;
}

echo "== smoke =="
node scripts/smoke.mjs

echo "== sweep =="
node scripts/sweep.mjs >/dev/null
node -e "
const r=require('./scripts/sweep-report.json');
const c={}; for(const x of r) c[x.status]=(c[x.status]||0)+1;
console.log('sweep status:', c);
const bad=r.filter(x=>x.status>=500);
if(bad.length){ console.log('5xx:'); for(const x of bad) console.log(' ',x.path,x.error); }
"

echo "== contract compare vs Laravel (:8000, optional) =="
if curl -sf http://127.0.0.1:8000/api/company >/dev/null 2>&1; then
  node scripts/compare.mjs | tail -4
else
  echo "Laravel oracle not running; skipped"
fi
