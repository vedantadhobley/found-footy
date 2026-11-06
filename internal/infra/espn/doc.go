// Package espn decodes an already materialized rich Gamecast/checkpoint JSON
// document into source-owned football observations. It performs no network I/O,
// patch/replay processing, identity binding, persistence, voting or workflow
// effects. Successful decoding does not establish freshness or write authority.
package espn
