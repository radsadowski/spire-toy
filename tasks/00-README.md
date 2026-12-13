# SPIFFE/SPIRE learn-by-doing track

Nine tasks. Do them in order. Each task adds one concept.

| # | Task | Concept |
|---|------|---------|
| 1 | Cluster and SPIRE install | server, agent, Controller Manager, CSI driver, trust domain |
| 2 | Plain gRPC services | baseline, no security |
| 3 | Fetch an SVID and look at it | Workload API, workload attestation |
| 4 | mTLS between services | X509Source, authorizers, URI SAN |
| 5 | Per-RPC authz interceptor | authN is not authZ |
| 6 | Attacker 1: wrong identity | handshake ok, policy denies |
| 7 | Attacker 2: no entry | selectors decide who exists |
| 8 | Watch rotation | continuous rotation, no restarts |
| 9 | Demo and write-up | consolidation |

## Fixed values

- Project path: `/Users/radosny/projects/spire-toy`
- Cluster name: `spire-toy`
- Trust domain: `example.org`
- App namespace: `shop` — ServiceAccounts `inventory`, `checkout`, `reporting`
- Attacker namespace: `rogue` — ServiceAccount `attacker`
- Service IDs:
  - `spiffe://example.org/ns/shop/sa/inventory`
  - `spiffe://example.org/ns/shop/sa/checkout`
  - `spiffe://example.org/ns/shop/sa/reporting`
- Versions observed on this cluster: SPIRE 1.16.0, spire-controller-manager 0.8.1,
  spiffe-csi-driver 0.4.0. Pin whatever `helm search repo` gives you.

## How pods reach the Workload API

The chart installs the SPIFFE CSI driver. Use this block in every pod that
needs an SVID. Do not use hostPath.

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

## How to talk to the server

The server is a StatefulSet with two containers. Always use:

```sh
kubectl -n spire exec statefulset/spire-server -c spire-server -- spire-server <cmd>
```

## Rules

- Go only. One module. No service mesh. No sidecars. No cert files on disk.
- Read the "Check" section before you start a task. Stop when every check passes.
- Write what you learned in `NOTES.md` after each task. Two or three sentences.
