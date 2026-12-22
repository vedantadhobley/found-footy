// X search selection is independent of API page policy and browser cleanup capability.
package discovery

import "errors"

// TwitterMode chooses one producer for an operation. Empty is never an off switch.
type TwitterMode string

const (
	TwitterDisabled TwitterMode = "disabled"
	TwitterAPI      TwitterMode = "api"
	TwitterFirefox  TwitterMode = "firefox"

	TwitterRouteVersion = 1
)

// Valid rejects mistyped selections rather than dispatching to a different source.
func (m TwitterMode) Valid() bool {
	return m == TwitterDisabled || m == TwitterAPI || m == TwitterFirefox
}

// TwitterRoute is recorded per checklist. Only a not-yet-bound storage record
// may omit mode. API routes must name the owner even before the first request.
type TwitterRoute struct {
	Version  int             `json:"version"`
	Mode     TwitterMode     `json:"mode,omitempty"`
	Provider TwitterProvider `json:"provider,omitempty"`
}

// Validate checks a bound route; callers must not infer a vendor from defaults.
func (r TwitterRoute) Validate() error {
	if r.Version != TwitterRouteVersion || !r.Mode.Valid() ||
		(r.Mode == TwitterAPI) != (r.Provider != "") || !r.Provider.Valid() {
		return errors.New("invalid Twitter discovery route")
	}
	return nil
}
