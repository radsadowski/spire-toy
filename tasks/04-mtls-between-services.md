# Task 4 — mTLS between the two services

## Concept
`X509Source` streams rotated SVIDs. `grpccredentials` turns it into gRPC
transport credentials. An authorizer decides which peer IDs are acceptable at
the TLS layer. Verification uses the `spiffe://` URI SAN, not a DNS name.

## Files you change
- `cmd/inventory/main.go`
- `cmd/checkout/main.go`
- `deploy/shop.yaml` — CSI volume on `inventory` too

## Steps

1. Give `inventory` the same CSI volume and env var as `checkout`.

2. In both binaries, replace the one-shot fetch with a long-lived source:
   ```go
   ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
   source, err := workloadapi.NewX509Source(ctx)
   cancel()
   if err != nil {
       log.Fatalf("no SVID within 30s: %v", err)
   }
   defer source.Close()
   ```
   One source per process. Share it.

3. Server:
   ```go
   td := spiffeid.RequireTrustDomainFromString("example.org")
   creds := grpccredentials.MTLSServerCredentials(source, source,
       tlsconfig.AuthorizeMemberOf(td))
   srv := grpc.NewServer(grpc.Creds(creds))
   ```

4. Client:
   ```go
   serverID := spiffeid.RequireFromString("spiffe://example.org/ns/shop/sa/inventory")
   creds := grpccredentials.MTLSClientCredentials(source, source,
       tlsconfig.AuthorizeID(serverID))
   conn, err := grpc.NewClient("inventory.shop.svc:8443",
       grpc.WithTransportCredentials(creds))
   ```

5. In the `Reserve` handler on the server:
   ```go
   id, ok := grpccredentials.PeerIDFromContext(ctx)
   log.Printf("Reserve peer=%s ok=%v", id, ok)
   ```

6. Build, load, deploy, restart both. Confirm `Reserve OK` and `peer=...`.

7. Experiment A — wrong audience. In `checkout`, change `serverID` to
   `.../sa/nobody`. Redeploy. Read the error. Revert.

8. Experiment B — SANs. From a debug pod:
   ```sh
   kubectl -n shop run tmp --rm -it --restart=Never --image=alpine/openssl -- \
     s_client -connect inventory.shop.svc:8443 -showcerts </dev/null 2>/dev/null \
     | openssl x509 -noout -text | grep -A2 "Subject Alternative Name"
   ```
   Expect a URI SAN only. No DNS SAN. The connection still worked.

## Questions to answer in NOTES.md
- Experiment A: which side rejected, and at what layer? What is the OIDC
  analogy for `AuthorizeID` on the client?
- Why does the server need no DNS SAN?
- `AuthorizeMemberOf(td)` on the server: can every pod in the trust domain
  reach the handler now? Is that a problem? Task 5 answers it.

## Check
- [ ] `checkout` logs `Reserve OK`.
- [ ] `inventory` logs `peer=spiffe://example.org/ns/shop/sa/checkout`.
- [ ] Experiment A fails with an error that names the unexpected ID.
- [ ] Experiment B shows a URI SAN and no DNS SAN.

## Pitfalls
- `NewX509Source` blocks until an SVID arrives. Always pass a context with a
  timeout. A pod with no identity must crash, not hang.
- Create the source before the gRPC server. Close it after.
