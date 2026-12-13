# Task 8 — Watch rotation happen

## Concept
Rotation is continuous. The agent pushes a new SVID on the open stream before
the old one expires. New connections use the new cert. Nothing restarts.

## Files you change
- `deploy/spire-values.yaml` — shorten the SVID TTL
- `cmd/inventory/main.go` — log when the SVID changes

## Steps

1. Find the TTL key for your chart version:
   ```sh
   helm show values spire --repo https://spiffe.github.io/helm-charts-hardened/ | grep -i -B2 -A2 ttl
   ```
   Set the X.509 SVID TTL to `2m`. Upgrade: `make spire-install`.

2. In `inventory`, after creating the source:
   ```go
   go func() {
       var last time.Time
       for range time.Tick(10 * time.Second) {
           svid, err := source.GetX509SVID()
           if err != nil {
               continue
           }
           if na := svid.Certificates[0].NotAfter; !na.Equal(last) {
               log.Printf("SVID rotated notAfter=%s", na)
               last = na
           }
       }
   }()
   ```
   Alternative: implement `workloadapi.X509ContextWatcher` and log in
   `OnX509ContextUpdate`. Try it if you want the push-based version.

3. Build, load, deploy, restart. Watch for 5 minutes:
   ```sh
   kubectl -n shop logs -f deploy/inventory | grep -E "rotated|Reserve"
   kubectl -n shop get pods -w
   ```

## Questions to answer in NOTES.md
- How far before expiry does rotation happen? Why not at expiry?
- An attacker dumped `checkout`'s memory at 10:00 and has the key. What can
  they do, and until when? What can they not do that a stolen Secret allows?
- Why does `checkout` never notice?

## Check
- [ ] `inventory` logs `SVID rotated` roughly every 60 s.
- [ ] RESTARTS stays 0 for all pods.
- [ ] `checkout` logs `Reserve OK` across at least three rotations.

## Pitfalls
- A TTL under 1m can cause agent churn. 2m is the floor for this exercise.
- Reset the TTL to the default when you finish, or leave it and note why.
