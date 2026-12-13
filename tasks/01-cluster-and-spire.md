# Task 1 — Cluster and SPIRE install

## Concept
SPIRE Server (CA), SPIRE Agent (one per node), Controller Manager (turns
ClusterSPIFFEID resources into registration entries), SPIFFE CSI driver
(mounts the agent socket into pods), trust domain.

## Files you create
- `kind-config.yaml`
- `deploy/spire-values.yaml`
- `Makefile` with targets `kind-up`, `spire-install`, `agents`, `entries`, `kind-down`

## Steps

1. Create the project and the git repo.
   ```sh
   mkdir -p /Users/radosny/projects/spire-toy && cd $_ && git init
   ```

2. `kind-config.yaml` — one control-plane node, two workers:
   ```yaml
   kind: Cluster
   apiVersion: kind.x-k8s.io/v1alpha4
   name: spire-toy
   nodes:
     - role: control-plane
     - role: worker
     - role: worker
   ```

3. `deploy/spire-values.yaml`:
   ```yaml
   global:
     spire:
       clusterName: spire-toy
       trustDomain: example.org
   spire-server:
     controllerManager:
       identities:
         clusterSPIFFEIDs:
           default:
             namespaceSelector:
               matchExpressions:
                 - key: kubernetes.io/metadata.name
                   operator: In
                   values: [shop]
   ```
   The last block restricts the chart's default identity to namespace `shop`.
   Task 7 depends on this.

4. Makefile:
   ```make
   HELM_REPO    = https://spiffe.github.io/helm-charts-hardened/
   SPIRE_SERVER = kubectl -n spire exec statefulset/spire-server -c spire-server -- spire-server

   kind-up:
   	kind create cluster --config kind-config.yaml

   spire-install:
   	helm upgrade --install --create-namespace -n spire spire-crds spire-crds --repo $(HELM_REPO)
   	helm upgrade --install -n spire spire spire --repo $(HELM_REPO) -f deploy/spire-values.yaml --wait

   agents:
   	$(SPIRE_SERVER) agent list

   entries:
   	$(SPIRE_SERVER) entry show

   kind-down:
   	kind delete cluster --name spire-toy
   ```
   The server pod has two containers: `spire-server` and
   `spire-controller-manager`. Always pass `-c spire-server`.

5. `make kind-up spire-install`.

6. Inspect:
   ```sh
   kubectl -n spire get pods -o wide
   kubectl -n spire get statefulset,daemonset,deployment
   make agents
   make entries
   ```
   Expect: `spire-server-0` (2/2), one `spire-agent` per worker, one
   `spire-spiffe-csi-driver` per worker, one OIDC discovery provider
   (ignore it for now).

7. Find how the socket reaches pods. Task 3 needs this.
   ```sh
   kubectl get csidriver
   kubectl -n spire get ds spire-spiffe-csi-driver -o yaml | grep -A3 hostPath
   ```
   Write down the driver name. Expect `csi.spiffe.io`.

## Questions to answer in NOTES.md
- Why does `agent list` show one agent per worker and none for the control plane?
- The agent SPIFFE IDs contain `k8s_psat`. What is that? Who verified it?
- `entry show` prints selectors on the default entry. Which ones? What does
  each one constrain?
- Why does the chart ship a CSI driver instead of telling you to use hostPath?

## Check
- [ ] `spire-server-0` is 2/2 Running; one agent and one CSI driver pod per worker.
- [ ] `make agents` shows one attested agent per worker.
- [ ] `make entries` shows the default entry with a `shop` namespace selector.
- [ ] You wrote down the CSI driver name.

## Pitfalls
- `kubectl exec deploy/spire-server` fails. The server is a StatefulSet.
- Chart versions move. Pin the versions `helm search repo` returns.
- If agents fail, read `kubectl -n spire logs ds/spire-agent` first.
