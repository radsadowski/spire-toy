# spire-toy

Learn-by-doing SPIFFE/SPIRE on kind: two Go gRPC services (`checkout` →
`inventory`) authenticated with SPIRE-issued X.509-SVIDs, two attacker pods
that fail differently, and one plaintext client that has no identity.

`inventory` listens on **one port (`:8443`) for both mTLS and plaintext gRPC**.
A cmux-style listener (`internal/portmux`) sniffs the first bytes of every
connection: a TLS ClientHello goes to the mTLS gRPC server, anything else goes
to a plaintext gRPC server. Both servers share the authz interceptor, so a
plaintext caller has no SPIFFE identity and receives `codes.Unauthenticated`.

```mermaid
flowchart LR
    subgraph CP["Control plane"]
        S["SPIRE Server (StatefulSet)<br/>CA + registration entries"]
        CM["Spire Controller Manager<br/>watches ClusterSPIFFEID"]
        DB[(Datastore)]
        S --- DB
        CM -->|creates entries| S
    end

    subgraph N1["Worker node 1"]
        A1["SPIRE Agent (DaemonSet)"]
        CSI1["SPIFFE CSI driver"]
        SO1[/"agent socket"/]
        A1 --- SO1
        CSI1 -->|"mounts socket"| SO1
    end

    subgraph N2["Worker node 2"]
        A2["SPIRE Agent (DaemonSet)"]
        CSI2["SPIFFE CSI driver"]
        SO2[/"agent socket"/]
        A2 --- SO2
        CSI2 -->|"mounts socket"| SO2
    end

    subgraph SHOP["namespace: shop"]
        INV["inventory pod<br/>sa: inventory<br/>one port :8443 via cmux"]
        CHK["checkout pod<br/>sa: checkout"]
        PLC["plaintext-client pod<br/>no SVID"]
        ATK["attacker-wrongid pod<br/>sa: reporting"]
    end

    subgraph ROUGE["namespace: rouge"]
        ATK2["rouge pod<br/>sa: attacker"]
    end

    A1 <-->|"node attestation + SVID requests"| S
    A2 <-->|"node attestation + SVID requests"| S

    CHK -.->|"Workload API"| SO1
    INV -.->|"Workload API"| SO2
    ATK -.->|"Workload API"| SO1
    ATK2 -.->|"Workload API"| SO1

    CHK ==>|"gRPC over mTLS (X.509-SVIDs)"| INV
    PLC ==>|"gRPC plaintext"| INV
    ATK ==x|"gRPC mTLS: PermissionDenied"| INV
```

- **checkout → inventory**: succeeds — valid SVID, in the policy allow-list.
- **plaintext-client → inventory** (`PLAINTEXT=true`, no SVID): the connection
  reaches the plaintext gRPC server and the authz interceptor returns
  `codes.Unauthenticated` (`no SPIFFE identity`).
- **attacker-wrongid** (`reporting` SA): handshake succeeds, RPC denied by the
  authz interceptor (`codes.PermissionDenied`).
- **rouge** (namespace `rouge`, excluded from the default `ClusterSPIFFEID`):
  never receives an SVID; crashes with "no SVID within 30s".

## Single port: mTLS + plaintext gRPC

`internal/portmux` wraps `net.Listen("tcp", ":8443")` with
[cmux](https://github.com/soheilhy/cmux) and splits the port into two
listeners. `cmd/inventory` serves the same API on both:

| Connection | Listener | gRPC server | Result |
| --- | --- | --- | --- |
| TLS ClientHello | `cmux.TLS()` | `grpccredentials.MTLSServerCredentials`, `AuthorizeMemberOf(example.org)` | SVID required; per-RPC policy checked |
| Anything else | `cmux.Any()` | no credentials, same authz interceptors | `Unauthenticated` (`no SPIFFE identity`); health check allowed |

`cmd/checkout` switches to the plaintext path with `PLAINTEXT=true`: it dials
`insecure.NewCredentials()` and never calls the Workload API for an SVID. The
`plaintext-client` Deployment in `deploy/plaintext.yaml` runs this pod.

## Run

```sh
make build load
kubectl apply -f deploy/shop.yaml -f deploy/attacker-wrongid.yaml \
  -f deploy/rouge.yaml -f deploy/plaintext.yaml
make demo
```

`make demo` prints the last logs of each pod. Expected: checkout OK, inventory
`peer=spiffe://example.org/ns/shop/sa/checkout ok=true`, plaintext-client
`Unauthenticated`, attacker-wrongid `PermissionDenied`, rouge `no SVID within
30s`.

See [`tasks/`](tasks/) for the step-by-step track and [`NOTES.md`](NOTES.md)
for the learning notes.
