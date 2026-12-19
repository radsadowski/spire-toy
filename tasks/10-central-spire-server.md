# Task 10 — Central SPIRE server for customer clusters

Tracks A and B differ: **Option B has one central SPIRE server.** Your
`mothership` cluster is the central SPIRE server. Its default context is
`kind-mothership`, matching `MOTHERSHIP_NAME=mothership` in the Makefile.
The customer cluster uses `kind-customer` by default. Its agent obtains
SVIDs from the central server. Customer pods still talk only to their
local agent socket.

## Concept

Workloads use local attestation while central issuance signs their SVIDs.
A join token enrolls the customer agent once. That token is not a password
that the application presents on every request.

## Files you change

- `deploy/spire-values.yaml`
- `tasks/NOTES.md`

## Steps

1. Check the mothership's trust domain:
   ```sh
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire get cm spire-server \
     -o jsonpath='{.data.server\.conf}' | grep -E 'trust_domain|default_x509_svid_ttl'
   ```
   Expect `example.org`. Every customer must use the same trust domain.

2. Enable join-token attestation on the central server. Add this section
   under the existing `spire-server` values, without removing the existing
   `controllerManager` block:
   ```yaml
   spire-server:
     nodeAttestor:
       joinToken:
         enabled: true
   ```
   Install the update. `helm upgrade` preserves the other values:
   ```sh
   make spire-install
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire rollout status \
     statefulset/spire-server
   ```

3. Check whether the server already knows agents other than the local agent:
   ```sh
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire exec statefulset/spire-server \
     -c spire-server -- spire-server agent list
   ```
   Existing agents from Tasks 1–9 belong to the mothership's nodes.

4. Choose a customer ID, for example `customer-a`. Generate a one-use token
   and store it in the shell, not in the task file:
   ```sh
   export CUSTOMER=customer-a
   export CUSTOMER_CTX=kind-customer
   export TOKEN=$(kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire exec \
     statefulset/spire-server -c spire-server -- spire-server token generate \
     -spiffeID spiffe://example.org/cluster/customer-a/agent -ttl 3600 | \
     awk -F': ' '{print $2}')
   ```
   This enrolls one agent. Inspect the generated entry before Task 11:
   ```sh
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire exec statefulset/spire-server \
     -c spire-server -- spire-server entry show | grep -A 7 customer-a
   ```

5. Make the central registration endpoint reachable for the learning track.
   Use a separate terminal:
   ```sh
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire port-forward svc/spire-server 8443:443
   ```
   The service exposes `443` for the registration connection, which is
   different from the server process's default internal registration port.
   This connection authenticates the **agent**. Do not expose the agent's
   Workload API socket beyond its node.

6. Save the signing chain as a bootstrap bundle for the customer:
   ```sh
   mkdir -p /tmp/spire-toy-customer
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire exec statefulset/spire-server \
     -c spire-server -- spire-server bundle show -format pem > \
     /tmp/spire-toy-customer/bundle.pem
   openssl x509 -in /tmp/spire-toy-customer/bundle.pem -noout -subject
   ```

## Questions to answer in tasks/NOTES.md

- Which piece establishes the server's signing authority?
- Which piece proves that an external agent node is allowed to join?
- Why does the customer's SVID flow not expose a remote Workload API?
- Which service requires lifecycle management and key custody in this setup?

## Check

- [ ] `joinToken` is enabled in `server.conf`.
- [ ] The command generates the customer agent's registration entry.
- [ ] Port forwarding allows access to the server at `host.docker.internal:8443`.
- [ ] You can show the bundle's subject with `openssl`.

## Pitfalls

- A token expires. Generate a new one rather than reuse an old token for a
  new cluster. Tokens are attestation credentials, not workload identities.
- Do not commit the token or the initial provisioning bundle to Git.
