# Live feed contracts

This directory pins the reviewed Found Footy export from Control.
Check the exported manifest against its independently supplied digest.
Run `sha256sum --check --strict SHA256SUMS` here after copying the files.
The Go publisher tests compare subjects and version 1 payloads against
the examples. See the [live feed contract](../../../../docs/api.md#nats-live-feed).
