// Browser ownership follows one discovery operation, not one Temporal run.
package discovery

import (
	"errors"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

// BrowserOwner separates a natural event from any later replay of that event.
// Docker identity is separate: a replacement instance has a different ID.
type BrowserOwner struct {
	EventID    uuid.UUID
	WorkflowID string
}

// NaturalBrowserOwner predicts the operation that will inherit provisional warm-up.
func NaturalBrowserOwner(id uuid.UUID) BrowserOwner {
	return BrowserOwner{EventID: id, WorkflowID: "event-" + id.String()}
}

// Validate forbids an incomplete identity from matching a legacy event-only label.
func (o BrowserOwner) Validate() error {
	if o.EventID == uuid.Nil || o.WorkflowID == "" || strings.TrimSpace(o.WorkflowID) != o.WorkflowID ||
		strings.IndexFunc(o.WorkflowID, unicode.IsControl) >= 0 {
		return errors.New("invalid browser owner")
	}
	return nil
}
