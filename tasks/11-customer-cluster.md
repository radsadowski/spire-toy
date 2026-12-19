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
   kind create cluster --config kind-customer-config.yaml --name spire-customer
   kubectl config get-contexts
   ```

2. Make the server's bootstrap trust bundle available over a local test HTTP
   server. Substitute your bundle URI as required for your host:
   ```sh
   python3 -m http.server 9099 --bind 0.0.0.0 --directory /tmp/spire-toy-customer
   ```
   The file is a public CA bundle, not the server's root private key. Do
   not use this plain HTTP endpoint for production.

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
     # The built-in join token plugin handles node attestation.
     # The k8s PSAT plugin is optional in this exercise.
     server:
       address: host.docker.internal
       port: 8443
     trustBundleURL: "http://host.docker.internal:9099/bundle.pem"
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

   Install the agent and the CSI driver:
   ```sh
   helm upgrade --install agent-customer spire \
     --repo https://spiffe.github.io/helm-charts-hardened/ \
     --namespace spire --create-namespace \
     --values deploy/customer/spire-agent-values.yaml --wait
   ```

4. Give the customer agent the one-use join token from Task 10:
   ```sh
   kubectl --context kind-spire-customer -n spire patch daemonset spire-agent \
     --type=json -p='[{"op":"replace","path":"/spec/template/spec/containers/0/args","value":["-config","/opt/spire/conf/agent/agent.conf","-joinToken","'"$TOKEN"'"]}]'
   kubectl --context kind-spire-customer -n spire rollout status ds/spire-agent
   ```
   The token was generated in your current shell, not stored in a chart or
   committed to Git. `-joinToken` is documented in the SPIRE Agent
   configuration reference. If you prefer file-based injection, use
   `-joinTokenFile` with a mounted bootstrap file.

5. Inspect the agent's configuration and trust bootstrap:
   ```sh
   kubectl --context kind-spire-customer -n spire get cm spire-agent \
     -o yaml | grep -A 12 -E 'agent \{|trust_bundle'
   kubectl --context kind-spire-customer -n spire logs ds/spire-agent | \
     grep -E 'attestation|trust_bundle|SVID'
   ```

6. Verify the customer node on the central server:
   ```sh
   kubectl --context kind-spire-toy -n spire exec statefulset/spire-server \
     -c spire-server -- spire-server agent list | grep -E 'customer-a|Token'
   ```
   Compare the assigned agent SPIFFE ID to the token's registration entry.

7. Inspect what the agent retained for subsequent requests:
   ```sh
   kubectl --context kind-spire-customer -n spire logs ds/spire-agent | \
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
