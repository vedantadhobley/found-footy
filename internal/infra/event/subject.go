// subject.go defines Found Footy's broker-local live feed. Each deployment
// has its own broker. The same subject identifies the same payload on both.
package event

// projectPrefix is the first subject token — the project identifier, matching
// the repo / container / network names.
const projectPrefix = "found-footy"

// Topic is the domain and action portion of a registered NATS subject.
type Topic string

const (
	// TopicFixtureStatus — batch of complete inline presentation
	// projections. It covers clock movement and status changes that stay within
	// one presentation state. Payload: FixtureStatusPayload. Disjoint from
	// TopicFixtureUpdate per cycle.
	TopicFixtureStatus Topic = "fixture.status"

	// TopicFixtureUpdate — batch of fixture ids whose authoritative snapshot
	// changed this cycle (new/removed event, kickoff, FT, score, result, metadata).
	// Payload: FixtureUpdatePayload. The consumer bulk-refetches GET /fixtures?ids=.
	TopicFixtureUpdate Topic = "fixture.update"

	// TopicEventUpdate — one event's authoritative public projection changed.
	// Payload: EventUpdatePayload. Emitted per-event by the async downstream
	// (not batched with the monitor cycle) after video/ranking mutations and
	// discovery completion; fires regardless of fixture state.
	TopicEventUpdate Topic = "event.update"
)

// Wire renders the full subject for both the NATS route and the envelope.
func (t Topic) Wire() string { return projectPrefix + "." + string(t) }

// String satisfies fmt.Stringer — the bare topic, NOT the wire subject.
func (t Topic) String() string { return string(t) }

// Valid reports whether t is one of the 3 registered topics. Guards the
// publisher against a typo before a message reaches the bus.
func (t Topic) Valid() bool {
	switch t {
	case TopicFixtureStatus, TopicFixtureUpdate, TopicEventUpdate:
		return true
	default:
		return false
	}
}
