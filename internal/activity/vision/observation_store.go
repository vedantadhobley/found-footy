// Observation storage fences model ownership and preserves shared retry accounting.
package vision

import (
	"context"
	"time"

	"github.com/google/uuid"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// ObservationStore persists generic inference, never a goal's acceptance verdict.
type ObservationStore interface {
	AcquireVisionObservation(context.Context, pg.AcquireVisionObservationInput) (pg.VisionObservationSnapshot, error)
	ReadVisionObservation(context.Context, string, uuid.UUID) (pg.VisionObservationSnapshot, error)
	CompleteVisionObservation(context.Context, uuid.UUID, uuid.UUID, dvision.ObservationResult) (pg.VisionObservationSnapshot, error)
	FailVisionObservation(context.Context, uuid.UUID, uuid.UUID, string, string, bool, time.Duration) (pg.VisionObservationSnapshot, error)
}
