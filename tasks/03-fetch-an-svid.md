# Task 3 — Fetch an SVID and look at it

## Concept
The Workload API is a local Unix socket. The caller presents no credential.
The agent attests the caller by inspecting the process, then returns an SVID.
The CSI driver only mounts the socket; it is not part of the trust decision.

## Files you change
- `deploy/shop.yaml` — CSI volume and env var on `checkout`
- `cmd/checkout/main.go` — fetch and print the SVID at startup

## Steps

1. Add to the `checkout` pod spec (from `00-README.md`):
   ```yaml
   env:
     - name: SPIFFE_ENDPOINT_SOCKET
       value: unix:///spiffe-workload-api/spire-agent.sock
   volumeMounts:
     - name: spiffe-workload-api
       mountPath: /spiffe-workload-api
       readOnly: true
   volumes:
     - name: spiffe-workload-api
       csi:
         driver: csi.spiffe.io
         readOnly: true
   ```

2. `go get github.com/spiffe/go-spiffe/v2`

3. At the top of `main()` in `checkout`:
   ```go
   ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
   svid, err := workloadapi.FetchX509SVID(ctx)
   cancel()
   if err != nil {
       log.Fatalf("fetch svid: %v", err)
   }
   leaf := svid.Certificates[0]
   log.Printf("id=%s notBefore=%s notAfter=%s uris=%v",
       svid.ID, leaf.NotBefore, leaf.NotAfter, leaf.URIs)
   ```

4. `make build load deploy`, then
   `kubectl -n shop rollout restart deploy/checkout`. Read the log.

5. Confirm the socket file name. Distroless has no shell, so use a debug
   container:
   ```sh
   kubectl -n shop debug -it deploy/checkout --image=busybox --target=checkout -- ls -l /spiffe-workload-api
   ```
   If the name is not `spire-agent.sock`, fix the env var.

6. Compare with the registration entry:
   ```sh
   kubectl -n spire exec statefulset/spire-server -c spire-server -- \
     spire-server entry show -spiffeID spiffe://example.org/ns/shop/sa/checkout
   ```

7. Experiment: create ServiceAccount `nobody` in `shop`. Point `checkout` at
   it. Redeploy. Read the log. Note the new SPIFFE ID. Revert.

## Questions to answer in NOTES.md
- The pod sent no token, password, or key. How did the agent know it was
  `checkout`? Write the chain: PID → ? → ? → selectors.
- What is the validity window? Why is it short?
- In step 7 the ID changed with the ServiceAccount. What does that tell you
  about what "identity" means here?

## Check
- [ ] Log shows `spiffe://example.org/ns/shop/sa/checkout`.
- [ ] Validity window is about 1 hour.
- [ ] You can explain the attestation chain without looking.

## Pitfalls
- If the pod stays `ContainerCreating`, the CSI driver name is wrong.
  `kubectl get csidriver` shows the real one.
- `FetchX509SVID` hangs when no entry matches. The 30 s timeout turns that
  into a crash you can see.
