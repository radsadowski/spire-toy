# Task 5 — Per-RPC authorization interceptor

## Concept
SPIFFE answers "who is calling". It has no roles or scopes. Policy is your
code. The peer SPIFFE ID is the principal, already verified, in the context.

## Files you create / change
- `internal/authz/authz.go`
- `internal/authz/authz_test.go`
- `cmd/inventory/main.go` — register interceptors, add health service
- `deploy/shop.yaml` — gRPC readiness probe on `inventory`

## Steps

1. `internal/authz/authz.go`:
   ```go
   package authz

   // Policy maps a gRPC FullMethod to the SPIFFE IDs allowed to call it.
   type Policy map[string][]spiffeid.ID

   const healthCheck = "/grpc.health.v1.Health/Check"

   func (p Policy) check(ctx context.Context, method string) error {
       if method == healthCheck {
           return nil
       }
       id, ok := grpccredentials.PeerIDFromContext(ctx)
       if !ok {
           return status.Error(codes.Unauthenticated, "no SPIFFE identity")
       }
       if !slices.Contains(p[method], id) {
           return status.Errorf(codes.PermissionDenied, "%s may not call %s", id, method)
       }
       return nil
   }

   func Unary(p Policy) grpc.UnaryServerInterceptor   { /* p.check, then handler */ }
   func Stream(p Policy) grpc.StreamServerInterceptor { /* same, with ss.Context() */ }
   ```

2. Test. `PeerIDFromContext` reads `peer.Peer.AuthInfo` of type
   `credentials.TLSInfo` and takes the leaf cert's URI SAN. Mint a leaf with
   `crypto/x509`:
   ```go
   tmpl := &x509.Certificate{
       SerialNumber: big.NewInt(1),
       NotAfter:     time.Now().Add(time.Hour),
       URIs: []*url.URL{{Scheme: "spiffe", Host: "example.org", Path: "/ns/shop/sa/checkout"}},
   }
   // self-sign with an ecdsa key; parse the DER back into *x509.Certificate
   ```
   Build the context:
   ```go
   ctx := peer.NewContext(context.Background(), &peer.Peer{
       AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{
           PeerCertificates: []*x509.Certificate{leaf},
       }},
   })
   ```
   Cases:
   - allowed ID → nil
   - unlisted ID → `codes.PermissionDenied`
   - no peer in context → `codes.Unauthenticated`
   - health check, no peer → nil

3. Wire into `inventory`:
   ```go
   checkout := spiffeid.RequireFromString("spiffe://example.org/ns/shop/sa/checkout")
   policy := authz.Policy{
       "/inventory.Inventory/Reserve": {checkout},
       "/inventory.Inventory/Get":     {checkout},
   }
   srv := grpc.NewServer(grpc.Creds(creds),
       grpc.ChainUnaryInterceptor(authz.Unary(policy)),
       grpc.ChainStreamInterceptor(authz.Stream(policy)))
   healthpb.RegisterHealthServer(srv, health.NewServer())
   ```

4. Add to the `inventory` container:
   ```yaml
   readinessProbe:
     grpc:
       port: 8443
   ```
   kubelet's probe has no SVID. Does the handshake succeed with
   `MTLSServerCredentials`? Test it. If the probe fails, that is the lesson.
   Choose one: a separate plain HTTP health port, or make client certs
   optional at the TLS layer. Write down which you chose and why.

5. `go test ./...`, then build, load, deploy.

## Questions to answer in NOTES.md
- Where does the principal come from? Why can the handler trust it without
  re-validating anything?
- Why not encode "can call Reserve" into the SPIFFE ID path?

## Check
- [ ] `go test ./internal/authz/...` passes with the four cases.
- [ ] `checkout` still logs `Reserve OK` in the cluster.
- [ ] `inventory` pod is Ready.

## Pitfalls
- If the test takes more than an hour, add a small seam that takes a
  `spiffeid.ID` directly, test that, and leave the TLS plumbing for later.
  Do not get stuck here.
