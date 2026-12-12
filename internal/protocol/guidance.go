package protocol

import "encoding/json"

// Guidance is advisory. Only the existing exit code and Retryable determine
// protocol control flow. Never copy request arguments into a suggested action.
type Guidance struct {
	Category string `json:"category"`
	Action   string `json:"action"`
	Hint     string `json:"hint"`
}

// MarkOutcomeUnknown also covers callers that preserve a timeout or cancellation
// exit code, or wrap the original data in a build or sequence report.
func (e *UpipeError) MarkOutcomeUnknown() {
	e.Retryable = false
	e.Guidance = &Guidance{"outcome_unknown", "verify_state",
		"Do not replay the request. Check the target state or existing job ID first."}
}

// Classify only wire discriminators. Messages and arbitrary result fields can
// contain application text, including text identical to a server error label.
func commandGuidance(command, code string, result json.RawMessage) *Guidance {
	switch code {
	case "INVALID_COMMAND_ARGS", "PARAMETER_VALIDATION_FAILED":
		return &Guidance{"invalid_arguments", "inspect_inputs",
			"Check required fields, types and choices using help <name> --inputs on the same target."}
	case "COMMAND_NOT_FOUND":
		return &Guidance{"unavailable", "discover_commands",
			"Check commands on the selected Editor or Player and verify the installed package."}
	case ReportedCommandFailure:
		var detail struct {
			Reason   string `json:"reason"`
			Injected *bool  `json:"injected"`
		}
		if json.Unmarshal(result, &detail) == nil {
			if command == "runtime_interact" && detail.Injected != nil && *detail.Injected {
				return &Guidance{"command_failed", "verify_state",
					"Input was injected. Query the control state before deciding whether to act again."}
			}
			if detail.Reason == "unavailable" {
				return &Guidance{"unavailable", "check_requirements",
					"Check the target mode, required packages and settings in the command diagnostics."}
			}
			if detail.Reason == "rejected" || (command == "runtime_interact" && detail.Injected != nil && !*detail.Injected) {
				return &Guidance{"command_rejected", "check_preconditions",
					"Inspect the rejection reason and current target state. Resolve the precondition before retrying."}
			}
		}
	}
	return &Guidance{"command_failed", "inspect_diagnostics",
		"Check the command diagnostics and target state. The operation may have made changes."}
}
