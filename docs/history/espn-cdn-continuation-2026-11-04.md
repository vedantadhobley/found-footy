# ESPN CDN continuation — November 4, 2026

## Scope and artifact

The user approved updating only the independent ESPN comparison campaign after
the [CDN decoder fix](../decisions/2026-11-03-espn-cdn-directives-replace-documents.md)
passed regression/race tests, the isolated image build and the exact completed-match
failure case. No Found Footy application deployment or provider cutover was authorized.

New image: `found-footy-provider-evaluation:be0c96b6cc1cb717`, image ID
`sha256:64e9bb165ee24544cf2186f26b9379606b9bfdb19159dd2585a2b7073b571a27`.
Compose uses the original declaration plus the checked-in
[continuation override](../../tools/provider-evaluation/campaign-cdn-continuation.compose.yaml).

## Preserved history and bounds

The predecessor had completed 72 captures, with no recorder children running.
Its latest captured kickoff was November 3 at 20:00 UTC, outside the new
coordinator's five-hour discovery lookback. No in-flight capture was interrupted.

The old coordinator stopped cleanly at 04:39:50–51 UTC. Its normal terminal
snapshot is `interrupted / coordinator_canceled`; this describes the intentional
coordinator stop, not failure of its completed captures. Do not restart it in
parallel with the continuation. Its original image/config pin was not rewritten.

Private evidence directories under workspace data:

- `data/found-footy/provider-campaign-2026-10-30/`: all predecessor recordings,
  reports, logs, original launch manifest and terminal campaign snapshot.
- `data/found-footy/provider-campaign-2026-11-04/`: fresh linked continuation.
  Its `launch.json` identifies the predecessor, image and carried-over limits.

Checksums of all predecessor files except the mutable campaign snapshot, lock
and transient snapshot files agree before and after rollout. The aggregate
checksum is `4d65b1ef98e436d2a117856d18e32ac27aefe4ce3ca8aed30cec91c9ce48a4ab`.
Read both directories together; neither replay nor this restart restores lost
historical packets or timing coverage.

The continuation permits 440 additional attempts: 72 + 440 = the original 512.
Its evidence stop threshold is 15,484,626,258 bytes. The predecessor closed at
1,694,194,386 apparent bytes, so the combined threshold stays below the original
16 GiB with closeout headroom. This remains a checked stop threshold, not a hard
filesystem ceiling; active writers can overshoot as documented originally.
The unchanged absolute deadline is November 10 at 05:00 UTC, midnight after
Monday, November 9 in America/New_York. CPU, memory, concurrency and process
caps remain four CPUs, 8 GiB/no swap, thirty-two children and 512 PIDs.

## Startup and acceptance

The host data parent is root-owned. Initial directory creation and ownership
setup required a scoped temporary root container; the new directory and launch
manifest were corrected to UID/GID 1000 with modes 0700/0600 before startup.
No predecessor recording or production file was changed by that setup.

The single campaign container started at **04:41:54 UTC**, with zero restarts
and no OOM. Its first successful discovery at **04:41:55** found five upcoming
pairs and three explicit `espn_event_not_matched` gaps. A subsequent successful
discovery at 04:42:54 confirmed continued operation. The earliest paired kickoff
is 17:45 UTC; its recording is due at 17:35. Waiting pairs are not capture proof.
Pairing corrections remain separate work; this fix changes only CDN delivery.

The inspected immutable image, UID, read-only root, private bind mount and all
resource limits match Compose. The four production application processes and
all inspected PostgreSQL, Garage and Temporal services retained their exact
container IDs, start times and restart counts. Production remains on `4a45e2a8`.

Natural in-play CDN delivery and complete post-update match windows remain
validation work. The preceding built-image smoke proved completed-match CDN
replacement and subsequent versions without errors, not future match coverage.

## November 15 closeout inspection

The retained `campaign.json` reports `complete / deadline_reached` at
November 10, 05:00:00 UTC, with eighty capture records. The campaign is no
longer collecting; no continuation or production provider cutover occurred.
Retained reports remain evidence for the native decoder and migration review,
not acceptance of an application-owned reader, timer or recovery workflow.
