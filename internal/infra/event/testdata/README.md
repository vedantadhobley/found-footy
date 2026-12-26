# Event contract fixtures

This directory pins the Found Footy v1 schemas and golden envelopes.
The [publisher tests](../publisher_test.go) round-trip the envelopes and
typed payloads. No other checkout, registry or broker is required.

Verify the snapshot here with `sha256sum -c SHA256SUMS`. When updating,
replace the JSON files and manifest together from the reviewed
`found-footy` export. Review the changes and run the event tests before
committing. Edit the shared contract at its source. The optional
[workspace messaging map](../../../../../../vedanta-dhobley/docs/topology.md#messaging--events)
identifies that owner.
