# spire-toy

Learn-by-doing SPIFFE/SPIRE on kind: two Go gRPC services (`checkout` →
`inventory`) authenticated with SPIRE-issued X.509-SVIDs, plus two attacker
pods that fail differently.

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
        INV["inventory pod<br/>sa: inventory"]
        CHK["checkout pod<br/>sa: checkout"]
        ATK["attacker-wrongid pod<br/>sa: reporting"]
    end

    subgraph ROGUE["namespace: rogue"]
        ATK2["attacker-noentry pod<br/>sa: attacker"]
    end

    A1 <-->|"node attestation + SVID requests"| S
    A2 <-->|"node attestation + SVID requests"| S

    CHK -.->|"Workload API"| SO1
    INV -.->|"Workload API"| SO2
    ATK -.->|"Workload API"| SO1
    ATK2 -.->|"Workload API"| SO1

    CHK ==>|"gRPC over mTLS (X.509-SVIDs)"| INV
    ATK ==x|"gRPC mTLS: PermissionDenied"| INV
```

- **checkout → inventory**: succeeds — valid SVID, in the policy allow-list.
- **attacker-wrongid** (`reporting` SA): handshake succeeds, RPC denied by the
  authz interceptor (`codes.PermissionDenied`).
- **attacker-noentry** (namespace `rogue`, excluded from the default
  `ClusterSPIFFEID`): never receives an SVID; crashes with "no SVID within 30s".

See [`tasks/`](tasks/) for the step-by-step track and [`NOTES.md`](NOTES.md)
for the learning notes.
