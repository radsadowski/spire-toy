#!/usr/bin/env bash
set -euo pipefail

kubectl apply -f deploy/shop.yaml -f deploy/attacker-wrongid.yaml -f deploy/rouge.yaml -f deploy/plaintext.yaml
kubectl -n shop rollout status deploy/inventory --timeout=120s
kubectl -n shop rollout status deploy/checkout --timeout=120s
kubectl -n shop rollout status deploy/plaintext-client --timeout=120s
kubectl -n shop rollout status deploy/attacker-wrongid --timeout=120s
sleep 40   # let the unregistered pod hit its 30 s SVID timeout

for d in shop/checkout shop/inventory shop/plaintext-client shop/attacker-wrongid rouge/rouge; do
  ns=${d%/*}; name=${d#*/}
  echo "=== $d"
  kubectl -n "$ns" logs "deploy/$name" --tail=3 || true
done

echo
echo "expected: checkout OK | inventory peer=checkout | plaintext Unauthenticated | wrongid PermissionDenied | rouge no SVID"
