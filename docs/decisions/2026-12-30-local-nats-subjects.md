# Use the same NATS subjects on independent brokers

The [August 15 decision](./archive-through-2026-08-16.md#2026-08-15--nats-subject-scheme-environment-is-a-subject-token-found-footyenvtopic)
put an environment token on every route because development and production
shared a broker. They now have independent brokers.

Publish each [live hint](../api.md#nats-live-feed) once on
`found-footy.<domain>.<action>`. The envelope carries the exact wire subject.
Keep the source stamp and version 1 payloads unchanged. Source records
provenance. Broker permissions restrict publication and consumption.

Update the grant, producer and subscriber together on each broker.
An old subscriber will miss new hints. Recover from HTTP snapshots after
reconnect. A rollback must restore the previous matching set.
