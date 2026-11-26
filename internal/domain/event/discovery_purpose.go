// Discovery purpose separates natural live collection from deliberate operator replays.
package event

// DiscoveryPurpose is durable provenance, never inferred from a workflow name or empty overrides.
type DiscoveryPurpose string

const (
	DiscoveryPurposeNaturalLive DiscoveryPurpose = "natural_live"
	DiscoveryPurposeOperator    DiscoveryPurpose = "operator"
)

// Valid permits missing historical purpose without treating it as a natural operation.
func (p DiscoveryPurpose) Valid() bool {
	return p == "" || p == DiscoveryPurposeNaturalLive || p == DiscoveryPurposeOperator
}
