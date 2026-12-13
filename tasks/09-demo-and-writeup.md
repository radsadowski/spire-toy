# Task 9 — Demo script and write-up

## Concept
Consolidation. If you can run it from scratch and explain it, you learned it.

## Files you create
- `scripts/demo.sh`
- `Makefile` target `demo`
- `NOTES.md` — final section

## Steps

1. `scripts/demo.sh`:
   ```sh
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
   ```
   `chmod +x scripts/demo.sh`.

2. Makefile:
   ```make
   demo:
   	./scripts/demo.sh
   ```

3. Clean run: `make kind-down kind-up spire-install build load demo`.

4. Final `NOTES.md` section. Answer in your own words:
   1. What is the "secret zero" problem? Why did no pod in this project need one?
   2. Two attestations happened. Name them, say who proved what to whom, and
      give the plugin used for each in this cluster.
   3. Attacker 1 passed the handshake. Attacker 2 never reached it. Why, in
      terms of registration entries and the authorizer?
   4. Map five SPIFFE/SPIRE concepts to OIDC/PKI concepts you already knew.
   5. What would you change before production? At least: server HA and
      datastore, CA key custody, selector narrowing (image, SA), default
      `ClusterSPIFFEID` scope, health probe strategy.

## Check
- [ ] `make kind-down kind-up spire-install build load demo` runs end to end
      on a fresh cluster and prints one success and two distinct failures.
- [ ] `go test ./...` passes.
- [ ] `NOTES.md` answers all five questions.

## Stretch (optional)
- Attacker 3: a pod that presents a self-signed cert from a different CA.
  Observe the handshake failure. Note this is plain PKI, not SPIFFE-specific.
- Replace the policy map with a ConfigMap reloaded on change.
- Issue a JWT-SVID from `checkout` with `workloadapi.NewJWTSource` and
  validate it in `inventory` with `jwtsvid.ParseAndValidate`. Compare the
  threat model with X.509-SVIDs.
- Look at the OIDC discovery provider the chart installed. Figure out what
  it is for and when you would use it.
