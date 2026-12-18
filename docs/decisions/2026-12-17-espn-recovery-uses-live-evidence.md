# Recover ESPN health from independent live match documents

**December 17, 2026 — deployed in `4f0b97ff`; live recovery validation pending.**
Supersedes the whole-coverage recovery rule in the
[native health decision](./2026-11-16-native-health-keeps-source-and-authority-scope.md).

The December 16 incident exposed a circular wait: a source restriction blocks
fixture completion, but expired final topics in the active set cannot supply
fresh evidence for clearing the restriction. Transport heartbeats can also
arrive without a new match document.

Keep source-wide detection and diagnostics over all current authorities.
To recover, require three probes at least 30 seconds apart, with no gap over
90 seconds. Each needs complete, cause-free, ready playing documents from at
least two distinct fixtures, received after the last probe (or last assessment
when starting). A heartbeat, no-op, replay while catching up, DB tick, terminal
or partial inventory cannot vote. No match or just one cannot clear the breaker.
New integrity conflicts reset the probes. An unavailable or unknown nonterminal
peer still blocks recovery except after six hours of both documented clock stall
or boundary warning and no progress. This isolates a stranded clock; it does
not infer full time. Ordered terminal episodes never veto live recovery merely
because their connections expire. A known resumption clears that exemption.

The tradeoff is that recovery can wait for concurrent games, and is evidence
of provider recovery, not proof of every match. Original fixture causes, source
generation reset, permission caps, readiness, leases and incident timers still
apply. Existing JSON records lack document timestamps or witness counts and
cannot provide new-style recovery credit. No schema or workflow command change.

After both the accepted final and the current ordered terminal episode have
passed configured grace, protocol or catch-up failure parks the reader using
the existing durable retry gate for at least one hour. Only after persistence
may the owner drain and exit. The watchdog can retry after expiry. This is
**not completion**: no fixture move, removal or release of retention obligations
is authorized by a timeout. See the [feed owner](../orchestration/football-feed.md)
and [remaining historical review](../todo.md#aud-provider-espn--migrate-the-primary-football-provider).
