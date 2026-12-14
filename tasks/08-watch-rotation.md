# Task 8 — Watch rotation happen

## Concept
Rotation is continuous. The agent pushes a new SVID on the open stream before
the old one expires. New connections use the new cert. Nothing restarts.

## Files you change
- `deploy/spire-values.yaml` — shorten the SVID TTL
- `cmd/inventory/main.go` — log when the SVID changes

## Steps

1. Set the X.509 SVID TTL in `deploy/spire-values.yaml`:
   ```yaml
   spire-server:
     defaultX509SvidTTL: 5m
   ```
   The chart camelCases this key (`defaultX509SvidTTL`) and writes
   `default_x509_svid_ttl` into the server config. The default is `4h` — that
   is why Task 3 showed a 4-hour validity. The key lives at the `spire-server`
   level, next to `caTTL` and `agentTTL`, not under `global`.

   Then upgrade and restart the server and inventory:
   ```sh
   make spire-install
   kubectl -n spire rollout restart statefulset/spire-server
   kubectl -n shop rollout restart deploy/inventory
   ```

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

3. Build, load, deploy, restart. Watch for 10 minutes:
   ```sh
   kubectl -n shop logs -f deploy/inventory | grep -E "rotated|Reserve"
   kubectl -n shop get pods -w
   ```

## How often will the log fire?

The agent re-fetches an SVID when it is close to expiry (its renewal window),
not as a fixed clock tick. It does NOT re-provision on every Workload API
call. So with `defaultX509SvidTTL: 5m` you should see a "SVID rotated" line
roughly every 2–3 minutes. With 2m it becomes very chatty — 5m is a better
floor for a visible but legible cadence.

## Questions to answer in NOTES.md
- How far before expiry does rotation happen? Why not at expiry?
- An attacker dumped `checkout`'s memory at 10:00 and has the key. What can
  they do, and until when? What can they not do that a stolen Secret allows?
- Why does `checkout` never notice?

## Check
- [ ] `inventory` logs `SVID rotated` every few minutes (roughly half to
      two-thirds of the TTL).
- [ ] RESTARTS stays 0 for all pods.
- [ ] `checkout` logs `Reserve OK` across at least three rotations.
- [ ] Each "rotated" line shows a later `notAfter` than the previous one.

## Pitfalls
- `helm show values ... | grep -i ttl` does not show the key: `ttl` in the
  values file only appears inside other keys' descriptions, not as a TTL knob.
  Use the key name from this task instead.
- A TTL under 2m can cause agent churn. 5m is the floor for this exercise.
- Changing the TTL restarts the server; existing SVIDs stay valid until they
  expire, so rotation is not instant.
- Reset the TTL to the default (`4h`) when you finish, or leave it and note
  why.
