# Task 13 — Central server outage: certificate expiry and recovery

Option B moves issuance to a shared service. This task tests what that means:
old valid certificates are useful for a while, but no new certificates are
issued while the central SPIRE server is unavailable.

## Concept

An outage is not the same thing as a revocation. The central server does not
need to be reachable for mTLS verification. It must be reachable for new
issuance, rotation, and changes to trust configuration.

## Files you change

- `deploy/spire-values.yaml` (central server only)
- `tasks/NOTES.md`

## Steps

1. Temporarily give the workload a short but testable lifetime while keeping
   the node agent's identity much longer:
   ```yaml
   spire-server:
     defaultX509SvidTTL: 2m
     agentTTL: 1h
     nodeAttestor:
       joinToken:
         enabled: true
   ```
   Keep the existing controller manager configuration. Upgrade and restart:
   ```sh
   make spire-install
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire rollout status \
     statefulset/spire-server
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n shop rollout restart deploy/inventory
   ```

2. Prove the healthy initial state. The customer pod must have a current
   customer-a SVID, and it must make a successful mTLS request to inventory.
   Record its `NotAfter` and the application log.

   Wait for the central server to mint one more SVID before proceeding.
   The rotation stream is the thing you are about to interrupt.

3. Stop only the central SPIRE server. Inventory keeps running:
   ```sh
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire scale \
     statefulset/spire-server --replicas=0
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire get pods
   ```

4. **Immediately make another application call and explain why it still
   works.** An already issued, unexpired SVID does not require a new
   signature or a round trip to the SPIRE server to be verified.

   Inspect the customer agent log for rotation failures:
   ```sh
   kubectl --context "${CUSTOMER_CTX:-kind-customer}" -n spire logs ds/agent-customer | \
     grep -iE 'error|failed|expire|renew|SVID'
   ```

5. Wait more than the two-minute SVID lifetime. Then force a **new**
   application connection, rather than relying on an established TLS
   session:
   ```sh
   kubectl --context "${CUSTOMER_CTX:-kind-customer}" -n shop rollout restart deploy/checkout
   kubectl --context "${CUSTOMER_CTX:-kind-customer}" -n shop logs deploy/checkout
   ```
   You should now see certificate/issuance errors or a handshake failure
   because the current client credential has expired and cannot be renewed.

   **Important detail:** an already-established TLS connection can remain
   valid after its certificate's `NotAfter`. The peer is not revalidated
   every RPC. Only a new handshake proves that the SVID is still usable.

6. Restore issuance:
   ```sh
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire scale \
     statefulset/spire-server --replicas=1
   kubectl --context "${MOTHERSHIP_CTX:-kind-mothership}" -n spire rollout status \
     statefulset/spire-server
   ```
   Verify that application mTLS works again without recreating any trust
   configuration. If the customer's agent had also expired, inspect that
   recovery separately. Do not assume that an old single-use join token can
   be reused.

7. Restore production-like TTLs for later use:
   ```yaml
   spire-server:
     defaultX509SvidTTL: 1h
     agentTTL: 24h
   ```
   Re-run `make spire-install`, and remove temporary bootstrap artifacts,
   including `/tmp/spire-toy-customer` and any join token files. There is
   no public bundle HTTP server to stop in this setup.

## Questions to answer in tasks/NOTES.md

- Which operations do not require a central SPIRE server to be alive?
- Why does a retained, unexpired SVID work while the server is down?
- Why must you force a fresh application connection in the failure case?
- What are the customer-side costs of centralizing SVID issuance?

## Check

- [ ] Application calls continue while the current SVID remains valid.
- [ ] Agent logs show stopped or failing renewal during the central outage.
- [ ] After expiry, a new connection fails because no current SVID can be
      issued.
- [ ] Restarting the server restores rotation and application access.
- [ ] TTLs are restored and temporary bundles/tokens are removed.

## Pitfalls

- Do not infer immediate loss of application traffic from the outage.
  Certificate validation is not certificate issuance.
- Do not use a very long outage relative to the agent SVID's lifetime:
  re-attestation may require credentials that the agent already consumed.
- If the endpoint has intermittent reachability, test certificate rotation
  and connection recovery separately rather than conflating them.
