# Twitter cookie writers share one numeric owner

**State:** implemented and tested locally; a diagnostic raw-auth image built
successfully. Not deployed. This fixes credential-file interoperability, not
the separate [upstream search outage](../todo.md#aud-twitter-search-outage--unusable-search-exhausts-every-event-independently).

## Context

The shared backup writer atomically replaces cookie snapshots with mode `0600`.
The pinned Playwright image runs `pwuser` as UID/GID `1001`, while the raw-login
image created `auth` as UID `1000`. Different account names are harmless;
different numeric owners are not. A snapshot written by one image was therefore
unreadable by the other despite both having access to the parent directory.
Group-writable directory permissions do not grant access to a mode-`0600` file.

## Decision

- Both Twitter browser images use numeric UID/GID `1001` for the cookie writer.
  Raw login explicitly creates that user/group; the headless Dockerfile asserts
  the pinned base's `pwuser` UID and GID, failing a build if either changes.
- Keep the atomic writer, private `0600` mode, shared parent-directory bind and
  separate raw/headless browser profiles. Do not widen credential permissions.
- Treat the numeric identity as a contract between these two images, not a
  global service-user convention. Worker/API identities remain unchanged.

## Validation and rollout

Offline storage-contract tests pin both Dockerfile declarations and exercise
real raw-capture and headless backup writes, requiring readable mode-`0600`
snapshots after each replacement. A local image build is not deployment or
proof of authenticated X search.

The diagnostic image also runs as a real `auth` account at UID/GID `1001` and
can read the existing private backup through a read-only mount. No shared
credential was replaced by that check.

Existing raw-Firefox profiles owned by UID `1000` are not migrated by this
source change. Inspect the exact environment-specific profile first; ownership
migration or replacement requires separate approval. Preserve the old profile
until that operation is reviewed. Do not add startup `chown`, broad `chmod`,
volume deletion or production recreation to this fix. After approved rollout,
verify capture, read/write interoperability and a usable search separately.
