// Search vendor identity belongs to the paid operation, never to the tweet or video.
package discovery

// TwitterProvider identifies the owner of an opaque search cursor.
type TwitterProvider string

const (
	TwitterProviderIO         TwitterProvider = "twitterapi_io"
	TwitterProviderSocialData TwitterProvider = "socialdata"
)

// Effective preserves the vendor of pre-selection policies and Temporal histories.
func (p TwitterProvider) Effective() TwitterProvider {
	if p == "" {
		return TwitterProviderIO
	}
	return p
}

// Valid rejects typos instead of silently choosing a different billable account.
func (p TwitterProvider) Valid() bool {
	switch p.Effective() {
	case TwitterProviderIO, TwitterProviderSocialData:
		return true
	}
	return false
}
