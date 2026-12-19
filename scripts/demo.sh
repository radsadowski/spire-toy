#!/usr/bin/env bash
set -euo pipefail

kubectl apply -f deploy/shop.yaml -f deploy/attacker-wrongid.yaml -f deploy/attacker-noentry.yaml
kubectl -n shop rollout status deploy/inventory --timeout=120s
kubectl -n shop rollout status deploy/checkout --timeout=120s
kubectl -n shop rollout status deploy/attacker-wrongid --timeout=120s
sleep 40   # let attacker-noentry hit its 30 s timeout

for d in shop/checkout shop/inventory shop/attacker-wrongid rogue/attacker-noentry; do
  ns=${d%/*}; name=${d#*/}
  echo "=== $d"
  kubectl -n "$ns" logs "deploy/$name" --tail=3 || true
done

echo
echo "expected: checkout OK | inventory peer=checkout | wrongid PermissionDenied | noentry no SVID"
