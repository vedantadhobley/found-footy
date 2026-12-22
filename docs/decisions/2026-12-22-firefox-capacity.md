# Serialize Firefox capacity checks through Docker start

Status: accepted, implemented locally for FF-038. No source switch.

Docker names prevent two creators from owning the same operation. They do
not stop different owners from counting the same free slot. A stopped owner
also retains its name but no running slot. Both paths exceeded a one-slot
test fleet in the [offline check](../testing.md#ff-109-offline-runtime-check).

Each worker and provisioning tool uses the same PostgreSQL database and
capacity configuration for a Docker network. Try a transaction advisory
lock for that network before inspecting the owner, counting running
containers and creating or restarting an instance. A verified running
owner can rejoin a full fleet. Reject incompatible memory or shared-memory
limits on reuse and dispatch without preventing owner-verified cleanup.

Wait outside the transaction on contention or a full fleet. Do not hold
the lock for Firefox readiness, searches or teardown. Database errors fail
the attempt; there is no local fallback. Once Docker start is in flight,
wait up to ten seconds for its answer even on caller cancellation. Preserve
the immutable ID for cleanup.

This coordinates participating callers, not Docker and PostgreSQL as one
atomic system. A lost database session, process death or an ambiguous
Docker timeout can leave an unresolved start. Mixed versions, manual
starts or clients using different databases cannot enforce the same cap.
Upgrade all provisioning callers before relying on this behavior.
Docker remains the inventory; there is no slot table or migration.

The default remains 16 running event containers **per network**, not
per worker. This is not a shared account request budget or permission to
activate browser discovery. The [account stop](./2026-12-22-browser-account-stop.md)
and [rollout gates](../design/proposals/discovery-route-and-browser-ownership.md#acceptance-and-rollout)
remain separate.
