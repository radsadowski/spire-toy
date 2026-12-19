# Task 12 — Customer identity and an application allow-list

This task uses the inventory server from the original track as the
mothership application. A customer calls it with a customer-specific SPIFFE
ID. A second, unregistered customer is rejected.

## Concept

Central registration does not itself grant access to an application. The
customer agent supplies identity evidence. The server issues a certificate.
Your application still decides which customer may perform an operation.

## Files you create / change

- `deploy/customer/workload.yaml`
- `cmd/checkout/main.go` (if the endpoint is hard-coded, make it configurable)
- `cmd/inventory/main.go` (policy)
- `tasks/NOTES.md`

## Steps

1. Register customer A's workload entry on the central server. Resolve the
   **current** customer agent's SPIFFE ID first. The workload needs that as
   its parent ID; the friendly customer ID is not a substitute.
   ```sh
   AGENT_ID=$(kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire exec \
     statefulset/spire-server -c spire-server -- spire-server agent list | \
     awk '/SPIFFE ID.*join_token/{print $NF; exit}')
   test -n "$AGENT_ID" || { echo "No current join-token agent found" >&2; exit 1; }

   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire exec statefulset/spire-server \
     -c spire-server -- spire-server entry create \
       -spiffeID spiffe://example.org/customer-a/checkout \
       -parentID "$AGENT_ID" \
       -selector k8s:ns:shop -selector k8s:sa:checkout
   ```
   The registration selectors describe the pod that the **customer agent**
   reports. They need no direct API connection from the central server to
   the customer cluster. Keep the customer name in the SPIFFE ID so this
   customer cannot impersonate a caller from another cluster. If you use
   several join-token agents, choose the ID from the agent's own
   `Node attestation was successful` log line rather than the first match.

2. Review the entry:
   ```sh
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire exec statefulset/spire-server \
     -c spire-server -- spire-server entry show \
       -spiffeID spiffe://example.org/customer-a/checkout
   ```

3. Reuse the checkout Deployment from the original project in the customer
   cluster. The `shop` namespace, `checkout` service account, and CSI volume
   must match the registration selectors. Use the standard `ReadOnly` CSI
   socket setup from `tasks/00-README.md`, not hostPath in real workloads.
   Load the existing image into the customer cluster:
   ```sh
   make build
   kind load docker-image --name "${CUSTOMER_NAME:-customer}" spire-toy/checkout:dev
   kubectl --context "${CUSTOMER_CTX:-kind-customer}" apply -f deploy/customer/workload.yaml
   ```

4. Make the inventory endpoint available to the customer for this local
   exercise:
   ```sh
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n shop \
     port-forward svc/inventory 9443:8443
   ```
   Point checkout at `host.docker.internal:9443` (the central service's
   forwarded address) with `INVENTORY_ADDR` and preserve its SPIFFE
   server-ID check for the inventory server. The supplied
   `deploy/customer/workload.yaml` sets that address and mounts the CSI
   socket.

   **Do not fetch a socket from the central cluster for this pod.** The
   customer agent's socket stays on its own node.

5. Fetch the customer's SVID and log its ID, issuer, and expiry:
   ```sh
   kubectl --context "${CUSTOMER_CTX:-kind-customer}" -n shop logs deploy/checkout | head -8
   ```
   Expected path:
   `spiffe://example.org/customer-a/checkout`. You should not see a SPIRE
   **agent** ID instead of a **workload** ID.

6. Permit exactly customer A in the inventory's authz policy, using the
   exact SPIFFE ID from step 1. Keep the existing per-RPC allow-list and
   interceptor from Task 5. Build, load, and restart inventory:
   ```sh
   make build load deploy
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n shop rollout restart deploy/inventory
   ```

7. Demonstrate the allowed call:
   ```sh
   kubectl --context "${CUSTOMER_CTX:-kind-customer}" -n shop logs deploy/checkout | tail -5
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n shop logs deploy/inventory | \
     grep customer-a
   ```

8. Repeat the workload for customer B with a new join token and a different
   cluster-specific SPIFFE ID. Register its workload with a different ID,
   `spiffe://example.org/customer-b/checkout`, but do **not** add it to the
   application's list. Its SVID is valid and its identity is central, but
   the application rejects its RPC. Explain the source of the rejection:
   TLS-layer or interceptor, according to the authorizer configured in
   Task 5.

## The two connections to keep separate

| Connection | Purpose | Who talks to whom? |
|---|---|---|
| Agent-to-server attestation and issuance | The customer agent gets an agent SVID and obtains workload SVIDs | Customer agent → mothership SPIRE server |
| Application | A verified customer workload calls a mothership API | Customer workload → inventory service |

**Authentication vs. registration:** a join token enrolls an agent node once;
it is not the customer application's long-lived bearer token.

**Authentication vs. authZ:** a valid SVID authenticates a workload. An
allow-list then permits or rejects the requested RPC.

## Questions to answer in tasks/NOTES.md

- Who observes the customer pod's namespace and service account?
- Who signs the customer pod's SVID?
- What remains unprotected if customer A and B share the same identity path?
- At which step does your application decide whether customer A can call
  `Reserve`, versus merely completing its handshake?

## Check

- [ ] `entry show` displays customer A's unique ID and selectors.
- [ ] Checkout's log shows exactly `spiffe://example.org/customer-a/checkout`.
- [ ] The call succeeds when only that exact customer ID is allowed.
- [ ] Customer B has a valid SVID but its call fails for a policy reason.

## Pitfalls

- If checkout sees no SVID, start at the central agent and central entry
  list, not at the application. A missing matching registration entry means
  no identity is issued.
- If the peer shows a local cluster identity instead of the customer ID,
  reconcile the cluster's registration selectors and identity path.
- Keep the join token strictly for initial enrollment. Workloads can also
  trust a fresh SVID only through attestation and a trust bundle, not by
  presenting the old token.
