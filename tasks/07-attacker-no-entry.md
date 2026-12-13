# Task 7 — Attacker 2: no registration entry, no SVID

## Concept
Attestation always runs. If no registration entry matches the computed
selectors, nothing is issued. The pod has no identity and cannot start a
handshake. Selectors decide who exists.

## Files you create
- `deploy/attacker-noentry.yaml`

## Steps

1. `deploy/attacker-noentry.yaml`: Namespace `rogue`; ServiceAccount
   `attacker`; Deployment `attacker-noentry` using the same attacker image,
   with the CSI volume and env var.

2. Deploy. Watch:
   ```sh
   kubectl -n rogue get pods -w
   kubectl -n rogue logs deploy/attacker-noentry
   ```
   Expect `no SVID within 30s`, exit, CrashLoopBackOff.

3. Confirm there is no entry:
   ```sh
   kubectl -n spire exec statefulset/spire-server -c spire-server -- \
     spire-server entry show | grep -c rogue
   ```
   Expect `0`.

4. Find the agent's view. Get the pod UID, then grep the agent logs:
   ```sh
   POD_UID=$(kubectl -n rogue get pod -l app=attacker-noentry -o jsonpath='{.items[0].metadata.uid}')
   kubectl -n spire logs ds/spire-agent --all-containers --prefix | grep "$POD_UID"
   ```
   Read the selectors the agent computed (`k8s:ns:rogue`, `k8s:sa:attacker`,
   pod labels, image). Attestation happened. Matching failed.

5. Break it on purpose. Apply:
   ```yaml
   apiVersion: spire.spiffe.io/v1alpha1
   kind: ClusterSPIFFEID
   metadata:
     name: too-broad
   spec:
     spiffeIDTemplate: "spiffe://{{ .TrustDomain }}/ns/{{ .PodMeta.Namespace }}/sa/{{ .PodSpec.ServiceAccountName }}"
     podSelector: {}
   ```
   Within a minute `attacker-noentry` starts and reaches the handshake. It
   still gets `PermissionDenied`, but it now has an identity you never
   intended to issue. Delete the resource. Restart the pod. Confirm it fails
   again.

## Questions to answer in NOTES.md
- Difference between attacker 1 and attacker 2, one sentence each.
- In step 5 the pod got an identity with no change to the pod. Who made that
  decision? Where does that put your security boundary?
- Write the rule about selector breadth in your own words.

## Check
- [ ] `attacker-noentry` is CrashLoopBackOff with `no SVID within 30s`.
- [ ] You found the agent log line listing the pod's selectors.
- [ ] Step 5: pod gets an SVID; after delete + restart it fails again.

## Pitfalls
- If the pod hangs instead of crashing, your Task 4 timeout is missing.
- The Controller Manager can take up to a minute to reconcile. Wait before
  concluding step 5 did nothing.
- Attacker 2 log lines are easy to miss among the agent's other logs. Grep
  by pod UID, not by name.
