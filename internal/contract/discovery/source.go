// Stable media references separate provider identity from expiring download URLs.
package discovery

import (
	"fmt"
	"net/url"
	"strings"
)

// CandidateSource identifies a discovery/resolution adapter, not football authority.
type CandidateSource string

const (
	CandidateSourceTwitter CandidateSource = "twitter"
	CandidateSourceESPN    CandidateSource = "espn"
)

// CandidateReference pins source identity and expected native incident context.
// A nominated clip does not prove that binding; its resolver verifies fresh
// metadata before bytes. Locators are deliberately absent from durable evidence.
type CandidateReference struct {
	Source  CandidateSource `json:"source"`
	ID      string          `json:"id"`
	MatchID string          `json:"match_id,omitempty"`
	PlayID  string          `json:"play_id,omitempty"`
}

// Validate rejects unsupported adapters and aliases which could count the same
// native item twice. Errors exclude untrusted URLs and provider response text.
func (r CandidateReference) Validate(pageURL string) error {
	if !decimalID(r.ID) {
		return fmt.Errorf("invalid media item identity")
	}
	switch r.Source {
	case CandidateSourceESPN:
		if !decimalID(r.MatchID) || !decimalID(r.PlayID) || pageURL != ESPNPageURL(r.ID) {
			return fmt.Errorf("invalid ESPN media reference")
		}
	case CandidateSourceTwitter:
		u, err := url.Parse(pageURL)
		if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			(u.Host != "x.com" && u.Host != "twitter.com") || r.MatchID != "" || r.PlayID != "" {
			return fmt.Errorf("invalid Twitter media reference")
		}
		parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
		if len(parts) != 3 || parts[0] == "" || parts[1] != "status" || parts[2] != r.ID {
			return fmt.Errorf("invalid Twitter media reference")
		}
	default:
		return fmt.Errorf("unsupported media source")
	}
	return nil
}

// ESPNPageURL canonicalizes a native clip ID without a signed CDN locator.
func ESPNPageURL(id string) string { return "https://www.espn.com/video/clip/_/id/" + id }

// decimalID bounds identities used in routes and worker scratch paths.
func decimalID(id string) bool {
	if len(id) == 0 || len(id) > 32 || id[0] == '0' {
		return false
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
