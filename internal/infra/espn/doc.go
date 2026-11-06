// Package espn decodes native Gamecast documents and offers a bounded Fastcast
// acquisition reader. Decode remains a pure conversion; Reader.Run connects
// only when explicitly called and separates catch-up from replay provenance.
// Neither path binds canonical IDs, persists application state, casts votes or
// starts workflows. Valid decoding/readiness never grants write authority.
package espn
