// Audit-scope tests prevent cross-fixture operation receipts from masquerading as fixture or event transitions.
package auditlog_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/auditlog"
)

// TestFootballCutoverAuditHasOnlyGlobalScope preserves strict scope rules for every existing kind.
func TestFootballCutoverAuditHasOnlyGlobalScope(t *testing.T) {
	record, err := auditlog.New(auditlog.KindFootballCutoverApplied, uuid.Nil, 0, map[string]any{"operation_id": uuid.New()})
	require.NoError(t, err)
	require.True(t, record.Valid())
	require.True(t, record.Kind().GlobalScoped())
	require.Zero(t, record.FixtureID())
	require.Equal(t, uuid.Nil, record.EventID())
	for _, tc := range []struct {
		kind    auditlog.Kind
		event   uuid.UUID
		fixture int64
	}{
		{auditlog.KindFootballCutoverApplied, uuid.Nil, 1},
		{auditlog.KindFootballCutoverApplied, uuid.New(), 0},
		{auditlog.KindFixtureActivated, uuid.Nil, 0},
		{auditlog.KindFixtureCompleted, uuid.Nil, -1},
		{auditlog.KindFixtureSourceAccessRecovered, uuid.Nil, 0},
		{auditlog.KindEventDetected, uuid.New(), 0},
		{auditlog.KindEventStable, uuid.Nil, 1},
		{auditlog.KindEventRemoved, uuid.New(), -1},
	} {
		_, err := auditlog.New(tc.kind, tc.event, tc.fixture, map[string]any{})
		require.Error(t, err)
	}
}
