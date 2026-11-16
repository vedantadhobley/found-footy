// Canonical publication identities separate structural invalidations from inline status patches without retaining source documents in workflow history.
package footballfeed

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/contract/fixturepresentation"
	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
)

// nativePublication hashes only public structural inputs. This internal equality
// token never travels through REST/NATS and is not an ordering or identity key.
// Status/clock are carried separately; ordinary retirement is not new activity.
func nativePublication(f *fixture.Fixture, events []*event.Event) *feedcontract.Publication {
	presentation := fixturepresentation.From(f.APIStatus, f.APIElapsed, f.APIExtra)
	canonical := *f
	canonical.State, canonical.OriginSource = "", ""
	canonical.APIStatus = fixture.APIStatus{}
	canonical.APIElapsed, canonical.APIExtra = nil, nil
	canonical.LastPolledAt, canonical.LastActivityAt = nil, nil
	canonical.CreatedAt, canonical.UpdatedAt = time.Time{}, time.Time{}
	if canonical.TerminalObservedAt != nil {
		canonical.CompletedAt = nil
	}
	// Completion flags, telemetry and media do not belong to the fixture owner.
	// Their independent event.update path must not cause whole-fixture refetches.
	publicEvents := make([]event.Event, 0, len(events))
	for _, current := range events {
		if current == nil || current.Removed {
			continue
		}
		item := *current
		item.NaturalKey, item.Native = "", nil
		item.DebounceCount = 0
		item.MonitorComplete, item.DownloadComplete = false, false
		item.Telemetry = nil
		item.CreatedAt, item.UpdatedAt = time.Time{}, time.Time{}
		publicEvents = append(publicEvents, item)
	}
	sort.Slice(publicEvents, func(i, j int) bool { return uuidLess(publicEvents[i].ID, publicEvents[j].ID) })
	// The payload contains no interfaces or fallible custom marshalers.
	encoded, err := json.Marshal(struct {
		Fixture fixture.Fixture
		Group   fixturepresentation.State
		Events  []event.Event
	}{canonical, presentation.PresentationState, publicEvents})
	if err != nil {
		// An unrepresentable timestamp must force dirty-ID recovery, never an
		// unchanged status patch. Canonical schema/domain validation prevents it.
		return nil
	}
	digest := sha256.Sum256(encoded)
	return &feedcontract.Publication{StructuralHash: hex.EncodeToString(digest[:]), Presentation: presentation}
}

// uuidLess gives membership a deterministic order independent of SQL row order.
func uuidLess(a, b uuid.UUID) bool { return a.String() < b.String() }
