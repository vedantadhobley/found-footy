// ESPN acquisition actions distinguish readiness transitions from source failure without logging protocol secrets.
package vocabulary

const (
	ActionESPNReaderState   Action = "espn_reader_state"
	ActionESPNReaderFailure Action = "espn_reader_failure"
)

// init registers only actions emitted by the native reader.
func init() { registerActions(ActionESPNReaderState, ActionESPNReaderFailure) }
