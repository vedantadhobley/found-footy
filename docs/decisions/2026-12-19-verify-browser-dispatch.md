# Check session ownership at dispatch and keep the dev display private

**Status:** Accepted in source, not rolled out. Extends
[dev session isolation](./2026-12-19-isolate-dev-browser-sessions.md).

Provisioning is independent of search. Refusing to provision a browser with a
legacy cookie mount could still leave it answering on the expected network
alias. Two UUIDs can also share that alias. Preserve the recorded address as
a workflow input, but inspect the event container on every browser attempt and
dial its full scoped name. A missing verifier, failed inspection, wrong mount
or stopped instance fails the attempt without starting a browser or using the
static service. This adds one local Docker inspection per fleet attempt, not a
registry, a workflow change or work on the API discovery path.

The dev login display uses loopback inside its own container. No HTTP proxy
attachment, published port, new password or shared session is required.
The [operator tunnel](../deployment.md#private-dev-login) pins a running dev
container and forwards through a private Unix socket. Its operator must have
Docker access. The private login starts capture only after a clean Firefox
exit so that startup cannot publish an old profile before Firefox locks it.
Closing Firefox alone does not establish a new login or authorize search.

Production retains its existing opt-in display contract. Keep it stopped
until access controls and any production actions are separately reviewed.
