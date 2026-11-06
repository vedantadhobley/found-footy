// Package football defines normalized source observations before canonical-ID
// binding and reconciliation. It has no provider client, storage or workflow
// dependencies. Validation proves structural coherence, never freshness,
// completeness of upstream coverage, authority or permission to cast votes.
//
// The ESPN migration introduces this contract without wiring it into the live
// application. Source references remain separate from public fixture/event IDs.
// Transport continuity, logical samples, authority epochs, debounce, application
// generations and external effects belong to the later integration boundary.
package football
