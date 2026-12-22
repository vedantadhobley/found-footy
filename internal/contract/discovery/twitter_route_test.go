// Route pins must be complete even when a vendor has a legacy default.
package discovery_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// TestTwitterRouteValidation distinguishes unbound enrollment from an executable choice.
func TestTwitterRouteValidation(t *testing.T) {
	for _, mode := range []discovery.TwitterMode{"", "typo", discovery.TwitterDisabled, discovery.TwitterFirefox, discovery.TwitterAPI} {
		for _, provider := range []discovery.TwitterProvider{"", "typo", discovery.TwitterProviderIO, discovery.TwitterProviderSocialData} {
			route := discovery.TwitterRoute{Version: 1, Mode: mode, Provider: provider}
			valid := (mode == discovery.TwitterAPI && (provider == discovery.TwitterProviderIO || provider == discovery.TwitterProviderSocialData)) ||
				((mode == discovery.TwitterDisabled || mode == discovery.TwitterFirefox) && provider == "")
			require.Equal(t, valid, route.Validate() == nil, "%+v", route)
			route.Version++
			require.Error(t, route.Validate())
		}
	}
}
