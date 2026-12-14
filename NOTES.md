# Learning notes — SPIFFE/SPIRE

## Task 3 — Fetch an SVID and look at it

### How did the agent know the caller was `checkout`?

The volume mount / CSI driver does NOT identify the workload. It only gives the
container access to the agent socket. The socket is one pipe per node, shared
by all pods on that node. The agent distinguishes callers by process identity.

The real chain:

```
1. client connects to the node's agent socket
2. agent asks the kernel who called  → PID (SO_PEERCRED), UID/GID
3. agent reads /proc/<pid>/cgroup    → pod UID
4. agent asks kubelet what pod <UID> is → namespace, serviceAccount, labels, image
5. those facts become selectors      → k8s:ns:shop, k8s:sa:checkout, ...
6. agent matches selectors against registration entries → match → signs SVID
```

PID → cgroup → pod UID → kubelet → selectors → entry match.

The identity comes from inside the node (kernel + kubelet). The caller presents
nothing; the platform already vouches for it. That is "passive attestation".

### Validity window

Observed: 4 hours (the TTL configured by this chart; defaults have been 1h-4h
across versions).

- It is NOT re-provisioned on every Workload API call. The workload fetches
  once, keeps the stream open, and the agent PUSHES a new SVID before the old
  one expires. No per-call provisioning, no polling.
- A short-ish TTL shrinks the theft window: a dumped key dies within one TTL.
  It also makes revocation effective — a revoked or dead workload stops
  mattering within hours.
- It is affordable because rotation is automatic; short certs cost no ops work.

### Step 7: identity and the service account

The SA does not "become" the identity. The ClusterSPIFFEID template derives
the SPIFFE ID from it:

```
spiffe://{{ .TrustDomain }}/ns/{{ .PodMeta.Namespace }}/sa/{{ .PodSpec.ServiceAccountName }}
```

- The SA (plus namespace) feeds the last two path segments.
- The SA is a SELECTOR, not the identity itself. Same SA name in another
  namespace gives a different SPIFFE ID.
- Change the template and the same pod with the same SA gets a different ID.
  Identity is our mapping, not a property of the pod.

## Task 4 — mTLS between the two services

### Experiment A: wrong AuthorizeID — which side rejected, and why

The CLIENT rejected, not the server. `AuthorizeID` is a client-side check:
the client verifies the SERVER's identity during the TLS handshake. When
`checkout` expected `.../sa/nobody` but the server presented `.../sa/inventory`,
the client aborted the handshake.

It is not a database lookup. The client compares the presented SPIFFE ID
against the one it is configured to expect; mismatch → reject.

OIDC analogy: the `aud` (audience) check. The client validates it is talking
to the right party, not "an invalid user is denied" — the client is pinning
who it will talk to, like checking `aud` on a token.

### Why no DNS SAN

The verification matches the SPIFFE ID in the URI SAN, not a hostname.
`inventory.shop.svc` is a routing address; it plays no role in the trust
decision. The identity is the `spiffe://` URI. That is also why the SPIFFE ID
stays stable across hostnames and aliases.

### AuthorizeMemberOf(td) on the server

At the TLS layer, any workload WITHOUT an SVID fails the handshake. But the
sharp version is the other direction:

> Every pod that HAS been issued an SVID (matched any registration entry)
> passes the handshake — including the `reporting` pod from Task 6.

`AuthorizeMemberOf(td)` authenticates membership and nothing more. On its own
that is a problem: anyone in the trust domain can call any method. This is
authentication without authorization. The handler-level "who may call which
method" is the Task 5 interceptor. The two gates compose: TLS proves "you are
a real workload in my trust domain", the interceptor proves "you may call
THIS method".

## Task 5 — Authz interceptor: principal and separation

### What is the principal, and why trust it without re-validation

The principal is the SPIFFE ID — spiffe://example.org/ns/shop/sa/checkout. It
is the authenticated identity making the call, like the `sub` claim in OIDC.
It arrives through the chain:

```
kernel: this process is pod checkout  →  SPIRE agent issues SVID
client presents SVID at handshake     →  server TLS verifies chain against trust bundle
grpccredentials wraps verified ID     →  drops it into the gRPC context
your interceptor reads it via PeerIDFromContext
```

Our code never looks at the certificate. The verification happened inside
MTLSServerCredentials (wrapHandshake) BEFORE gRPC invokes any interceptor. The
context carries the RESULT of cryptographic verification, not a claim the
client asserted. That differs from OIDC bearer tokens (where you validate the
JWT yourself); here the transport IS the validation.

### Why not encode "can call Reserve" into the SPIFFE ID path

- Permissions change more often than identities. An ID must be stable; a
  permission changes with every feature.
- It destroys delegation: no way to say "same principal, different rights in
  two systems".
- It is the same anti-pattern as roles in usernames — the ID is the username,
  the policy map is the group membership.
- Bottom line: the SPIFFE ID names the caller; the policy map decides what that
  caller may do. Identity should be stable; permissions are a separate, more
  volatile layer.

## Task 6 — Attacker 1: valid SVID, wrong identity

### At which layer was the attacker stopped; why did the handshake succeed

The TLS handshake only proves the caller is a legitimate member of the trust
domain. `reporting` has a valid SVID (matched the shop ClusterSPIFFEID), so the
handshake succeeded. The interceptor stopped it: `reporting` is not in the
Reserve allow-list. So: stopped at the AUTHORIZATION layer, not the TLS layer.

Registration is not done through the Workload API. Registration happens on the
SPIRE server (Controller Manager reads ClusterSPIFFEID and creates entries).
The Workload API/socket only fetches the SVID afterward.

### "Is in the trust domain" as the only check

Membership is an authentication claim, not a permission. A normal pod with a
valid entry is indistinguishable from an attacker at the TLS layer. The
REGISTRATION PATH is the security boundary: whoever can cause a Registration
Entry to exist controls what identities exist. Protect it with RBAC on
ClusterSPIFFEID resources and GitOps review. Also narrow the default
ClusterSPIFFEID scope and selectors (SA, image).

### OIDC analogy for step 4 (grant Get, keep Reserve denied)

Per-endpoint scopes/claims at the resource server. Policy allow-list per
FullMethod ≈ required scope per endpoint. `reporting` with Get but not Reserve
≈ a token with scope:inventory:get but not scope:inventory:reserve. The
enforcement point is the resource server (the interceptor), not the IdP. The
IdP authenticates; the resource server authorizes.

## Task 7 — Attacker 2: no registration entry, no SVID

### Difference between attacker 1 and attacker 2

Attacker 1 is UNAUTHORIZED: it has a valid identity (SVID) but no permission,
so the interceptor denies it. Attacker 2 is UNIDENTIFIED: it has no identity at
all, so it cannot even start a handshake. Attacker 2 got nothing because the
default ClusterSPIFFEID was scoped with namespaceSelector In [shop] — no entry
was ever created for rogue pods. No entry → no SVID → crashloop.

### Step 5: who made the decision; where the security boundary is

The Controller Manager watches ClusterSPIFFEID resources and turns them into
registration entries. The too-broad CR (empty podSelector, no namespace
selector) matched every pod in the cluster, so the Controller Manager started
issuing identities to rogue pods. No pod changed — the CR did.

Security boundary: whoever can create or modify ClusterSPIFFEID resources
controls the entire identity space. The control plane (RBAC on the
spire.spiffe.io CRDs) becomes the identity authority. GitOps + restricted RBAC
is the production answer.

### Selector breadth rule

The identities that exist in the cluster are exactly what the selector rules
match. A broad rule (no namespace filter, empty pod selector) silently hands
out identities to workloads never intended. Narrow selectors (namespace +
service account + image) mean fewer accidental identities.

### Why the pod STILL got PermissionDenied after getting an SVID

Getting an identity only changes authentication. With an SVID the rogue pod
completes the handshake and becomes like attacker 1 — but the inventory policy
map still does not list it for Reserve, so the interceptor denies it. Identity
issuance and authorization are separate gates.

## Task 8 — Watch rotation

### How far before expiry does rotation happen; why not at expiry

The agent renews the SVID when the current one approaches expiry, within a
renewal window, NOT at the expiry moment. Reasons:

- New connections must never fail. Every handshake needs a currently-valid
  cert; renewing at NotAfter would race against the exact moment of expiry.
- Buffer against latency and stream failures — renew early, retry if needed,
  never expose an invalid cert.
- Established TLS connections survive cert expiry (session keys negotiated at
  handshake; the cert is not revalidated mid-stream), so "lost connection" is
  not the reason — "new connections must always succeed" is.

### Attacker dumped checkout memory at 10:00 — what they can and cannot do

They have at most one TTL (~2–4 minutes) before the dumped key expires:

- CAN: present that SVID and complete an mTLS handshake, impersonating
  checkout. Authorization still gates endpoints — they can only call what the
  checkout identity is allowed to call (same as attacker-wrongid).
- CANNOT renew: getting a fresh SVID requires being the attested process on
  the node. The key lapses and stays lapsed.
- A stolen k8s Secret is different: it is static (no expiry) and often shared
  across many pods — one leak compromises every consumer, forever. A dumped
  SVID key is one pod, for minutes.

### Why the legitimate checkout pod never notices

Rotation is invisible to the app: the stream quietly swaps the certificates
underneath X509Source. No restart, no error, no reconnect — the TLS config
keeps handshaking with whatever SVID is current. Rotation happens inside the
subscription the app already holds.

### Multiple replicas: same identity, different keys

All replicas of one Deployment share the same SPIFFE ID, because the
ClusterSPIFFEID template derives it from namespace + service account, which
all replicas share:

```
spiffe://{{ .TrustDomain }}/ns/{{ .PodMeta.Namespace }}/sa/{{ .PodSpec.ServiceAccountName }}
```

But each replica holds its OWN private key and its own SVID — same identity
card, different physical key per instance. Implications:

- Authorization cannot tell replicas apart — they are all .../sa/checkout.
  Correct for a stateless service: policy deals with the workload, not the
  instance.
- Compromise is per-instance: dumping one replica's memory gives that key
  only, expiring in minutes; other replicas' keys are untouched.
- For per-pod identity, change the template to use {{ .PodMeta.UID }} — then
  the identity means "this exact pod", not "this service".