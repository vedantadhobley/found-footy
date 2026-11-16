// Native publication state separates structural refetches from the existing inline fixture-status projection.
package footballfeed

import "github.com/vedantadhobley/found-footy/internal/contract/fixturepresentation"

// Publication is a bounded public projection fingerprint, not a provider
// revision or an acknowledgement. StructuralHash includes fixture grouping,
// ordering and event membership/facts; ordinary clock and same-group status
// changes belong only in Presentation. A nil publication retains the previous
// full-dirty workflow contract for historical activity results.
type Publication struct {
	StructuralHash string
	Presentation   fixturepresentation.Projection
}
