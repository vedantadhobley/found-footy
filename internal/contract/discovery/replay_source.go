// Replay source choices opt one prepared operator operation into API discovery without changing ordinary events.
package discovery

// ReplaySearchSource is an optional immutable override, never a credential or a
// general workflow source selector. Empty retains the recorded worker policy.
type ReplaySearchSource string

const (
	// ReplaySearchSourceConfigured preserves historical inputs with no override.
	ReplaySearchSourceConfigured ReplaySearchSource = ""
	// ReplaySearchSourceTwitterAPI selects API pages for one prepared search replay.
	ReplaySearchSourceTwitterAPI ReplaySearchSource = "twitterapi"
)

// Valid rejects unknown overrides before preparation or external effects.
func (s ReplaySearchSource) Valid() bool {
	return s == ReplaySearchSourceConfigured || s == ReplaySearchSourceTwitterAPI
}
