# Task 11 — Customer agent: central SVID registration and issuance

This task installs no SPIRE server in the customer cluster. Only agents,
the CSI driver, and one workload run locally. The workload obtains an X.509
identity through the agent-to-server connection from Task 10.

## Concept

Node attestation enrolls the customer agent with the central server.
Local workload attestation retrieves the pod's platform facts, but the
central server signs the customer's workload SVID.

## Files you create

- `kind-customer-config.yaml`
- `deploy/customer/spire-agent-values.yaml`
- `/tmp/spire-toy-customer/` (bootstrap material; never commit this directory)

## Steps

1. Start the customer cluster:
   ```yaml
   # kind-customer-config.yaml
   kind: Cluster
   apiVersion: kind.x-k8s.io/v1alpha4
   nodes:
     - role: control-plane
     - role: worker
   ```
   ```sh
   make customer-kind-up
   kubectl config get-contexts
   ```
   The create target uses the `CUSTOMER_NAME` from the Makefile
   (`customer` by default, so the context is `kind-customer`). If your
   existing cluster has another name, export an override before you run
   the remaining commands:
   ```sh
   export CUSTOMER_CTX=kind-spire-customer-toy   # example: your existing cluster
   export MOTHERSHIP_CTX=kind-mothership         # the current central cluster
   ```

2. Copy the public bootstrap bundle generated in Task 10 into every
   customer node. This avoids a plain HTTP server; the chart accepts
   `trustBundleHostPath` on an existing node:
   ```sh
   for NODE in $(kubectl --context "${CUSTOMER_CTX:-kind-customer}" get nodes \
     -o jsonpath='{.items[*].metadata.name}'); do
     docker exec "$NODE" mkdir -p /opt/spire-toy-customer
     docker cp /tmp/spire-toy-customer/bundle.pem \
       "$NODE:/opt/spire-toy-customer/bundle.pem"
   done
   ```
   Use the same node-provisioning mechanism in your environment. Do not
   put the root signing key into a Secret or into this bundle file. The
   bundle contains CA certificates, not the private signing key.

3. Write `deploy/customer/spire-agent-values.yaml`:
   ```yaml
   global:
     spire:
       clusterName: customer-a
       trustDomain: example.org
       namespaces:
         create: true

   spire-server:
     externalServer: true

   spire-agent:
     # Disable k8s PSAT, then enable exactly one node attestor: join_token.
     # This chart validates that constraint at render time.
     nodeAttestor:
       k8sPSAT:
         enabled: false
     unsupportedBuiltInPlugins:
       nodeAttestor:
         join_token:
           plugin_data: {}
     server:
       address: host.docker.internal
       port: 8443
     trustBundleHostPath: /opt/spire-toy-customer/bundle.pem
     trustBundleFormat: pem
   spire-spiffe-oidc-discovery-provider:
     enabled: false
   ```
   Render the chart before applying it:
   ```sh
   helm template agent-customer spire \
     --repo https://spiffe.github.io/helm-charts-hardened/ \
     --namespace spire --create-namespace \
     --values deploy/customer/spire-agent-values.yaml | \
     egrep 'kind: (Deployment|StatefulSet|DaemonSet)' | sort | uniq -c
   ```
   A server StatefulSet must not appear.

   Install the CRDs, agent, and CSI driver:
   ```sh
   make customer-install
   ```
   The target runs `customer-crds` before the chart installation. This
   ordering is necessary because the full chart creates ClusterSPIFFEID
   and registration resources, even when its SPIRE server is disabled.
   The values above disable PSAT as well, so this exercise uses only
   join-token attestation.

4. Give the customer agent the one-use join token from Task 10:
   ```sh
   make customer-join-token TOKEN="$TOKEN"
   ```
   The target adds `-joinToken` to the agent arguments and waits for the
   daemon set to become ready. It refuses to patch if the variable is
   empty. The token stays out of the chart and Git. If you prefer
   file-based injection, use the same logic with the agent's documented
   `-joinTokenFile` argument and a mounted bootstrap file.

5. Inspect the agent's configuration and trust bootstrap:
   ```sh
   kubectl --context "${CUSTOMER_CTX:-kind-customer}" -n spire get cm spire-agent \
     -o yaml | grep -A 12 -E 'agent \{|trust_bundle'
   kubectl --context "${CUSTOMER_CTX:-kind-customer}" -n spire logs ds/spire-agent | \
     grep -E 'attestation|trust_bundle|SVID'
   ```

6. Verify the customer node on the central server:
   ```sh
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire exec statefulset/spire-server \
     -c spire-server -- spire-server agent list | grep -E 'customer-a|Token'
   ```
   Compare the assigned agent SPIFFE ID to the token's registration entry.

7. Inspect what the agent retained for subsequent requests:
   ```sh
   kubectl --context "${CUSTOMER_CTX:-kind-customer}" -n spire logs ds/spire-agent | \
     grep -iE 'renew|SVID|mint|rotate'
   ```

## Questions to answer in tasks/NOTES.md

- Where does the customer pod's certificate get signed?
- Why does Task 11 have agents but no SPIRE server StatefulSet?
- Which SPIFFE ID is the agent's identity, and which is the workload's?
- Which objects must you provision securely before this works?

## Check

- [ ] The customer has no SPIRE server pods.
- [ ] The customer has an agent socket and a CSI driver pod.
- [ ] The central server lists an agent for `customer-a`.
- [ ] `agent.conf` points at the **central** endpoint rather than localhost.
- [ ] The trust bundle loaded without verification errors.

## Pitfalls

- The workdir, host hostname and ports are for the local learning track.
  Use a genuine, encrypted agent-to-server endpoint in a shared network.
- `host.docker.internal` is reachable on Docker Desktop. On other runtimes,
  use an appropriate route from kind to the service. Test reachability
  before debugging attestation.
- A join token can be used once. Reuse across agents is not valid.
- An old expired agent SVID may force a bootstrap. A new token is only for
  that enrollment and does not replace the workload's renewal flow.
