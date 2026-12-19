# Isolate dev browser sessions from the production cookie channel

**Status:** Accepted in source. No rollout or credential transfer.

**One account is intentional for now.** Dev and production can sign in to
the same authorized account. They do not need separate accounts or share a
writable session file. Account restrictions and service limits still apply
across both environments.

Compose networks separated container lifecycles, but both environments mounted
the same host directory. Even an empty Firefox profile could load the other
environment's session, and a login in dev could replace its backup. A different
filename is insufficient: event browsers mount the parent at `/config` and
read a fixed filename.

- Dev uses a new named volume for the snapshot directory and a separate new
  raw-login profile volume. Do not seed either from an old profile. The browser
  services receive no application env file. The worker's static service URL
  points to the local Compose service.
- Compose passes the same daemon volume name to the worker for dynamic
  browsers. A configured name takes precedence over the legacy host path;
  malformed names fail closed. Production retains the host directory contract.
  The [numeric owner](./2026-11-21-twitter-cookie-writers-share-numeric-owner.md)
  and atomic directory replacement requirements still apply.
- Provision refuses a running or stopped container with a different session
  mount. Ownership-based release and cleanup still work. Recreate the dev
  services before use; restarting an existing container cannot change mounts.
  Existing containers, profiles and host snapshots are not migrated or erased.

This supersedes the shared writable session, not the shared account or the separation of
[operator login](./2026-08-19-raw-firefox-owns-operator-login.md) and search.
It does not authorize an account, enable a provider or prove media delivery.
See the [service ledger](../twitter-service.md) for failure semantics.
