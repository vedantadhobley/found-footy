# Twitter cookie writers share one numeric owner

**State:** implemented and tested; the corrected raw-login image was deployed
on November 21. The headless build assertion awaits its next release. This
fixes credential-file interoperability, not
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

## Scoped production rollout — November 21

The user approved starting only the corrected production login terminal and
capturing fresh cookies after operator login. Compose built and started
`found-footy-prod-twitter-vnc:0abefa087ed8ee16e4664978b1bbb3a13cca52e0`, image
identity `sha256:1ee7ffc848e7817aa5f1ea0083beb7dc7c83a78630c08179ae7c636179efb8af`.
The production profile volume did not exist; Compose created it. No existing
profile was migrated, removed or reused. The UID-1000 dev profile is untouched.

Readiness checks at 20:56 UTC confirmed UID/GID `1001`, access to the private
backup and writable parent, an 8 GiB container cap, no published host ports,
HTTP 200 for noVNC, and a WebSocket 101 with an RFB banner. The capture service
reported the expected release and `waiting_for_login`; no fresh capture was
yet established. All four application containers retained their exact IDs,
start times and `c1794f5` images. Search-health changes were not deployed.

Fresh-cookie capture, static verification and usable-search recovery are
separate acceptance facts. This startup is not proof of them. A forced static
`/auth/verify`, discovery replay or terminal removal still needs its own
approval.
