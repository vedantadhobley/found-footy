// Package footballfeed shares fixture-owner identity and wake routing without binding workflows to an adapter.
package footballfeed

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// ChangedSignal carries a hint to reread durable source state, never source facts.
const ChangedSignal = "football-feed.changed"

// Wake identifies ordered evidence from one reader claim. Old claims cannot wake
// a successor into replaying a stale snapshot; the owner always rereads storage.
type Wake struct {
	SessionID uuid.UUID
	Ordinal   int64
}

// FeedWorkflowID gives one authority epoch one owner without embedding provider
// names, player metadata or mutable competition routing in application identity.
func FeedWorkflowID(authority football.SourceAuthority) string {
	return fmt.Sprintf("football-feed-%d-%d", authority.FixtureID, authority.Epoch)
}

// ReaderTaskQueue isolates long-lived sockets from general and vision work.
func ReaderTaskQueue(base string) string { return base + "-espn-reader" }
