# Task 6 — Attacker 1: valid SVID, wrong identity

## Concept
A legitimate workload with an identity your policy does not list. The TLS
handshake succeeds. The RPC is denied. This is the everyday "unauthorized
service" case, not an exotic attack.

## Files you create
- `cmd/attacker/main.go`
- `deploy/attacker-wrongid.yaml`
- `Makefile` — add `attacker` to `IMAGES`

## Steps

1. `cmd/attacker/main.go`: copy `checkout`. Change the log prefix to
   `[attacker]`. Every 5 s call `Reserve`, then `Get`. Log each result.

2. `deploy/attacker-wrongid.yaml`: ServiceAccount `reporting` in namespace
   `shop`; Deployment `attacker-wrongid` with the CSI volume and env var from
   `00-README.md`.

3. Build, load, deploy. Read logs:
   ```sh
   kubectl -n shop logs deploy/attacker-wrongid
   kubectl -n shop logs deploy/inventory | grep reporting
   ```

4. Grant partial access. In `inventory`, add
   `spiffe://example.org/ns/shop/sa/reporting` to the `Get` allow-list only.
   Redeploy `inventory`. Confirm `Get OK` and `Reserve PermissionDenied`
   appear together in the attacker log.

## Questions to answer in NOTES.md
- At which layer was the attacker stopped? Why did the handshake succeed?
- The attacker did nothing wrong. It is a normal pod. What does that say
  about "is in the trust domain" as your only check?
- What is the OIDC analogy for step 4?

## Check
- [ ] Attacker logs `Reserve: rpc error: code = PermissionDenied`.
- [ ] `inventory` log names `spiffe://example.org/ns/shop/sa/reporting`.
- [ ] After step 4: `Get OK` and `Reserve` denied, in the same log.

## Pitfalls
- Policy lives in `inventory`. In step 4 redeploy `inventory`, not the attacker.
