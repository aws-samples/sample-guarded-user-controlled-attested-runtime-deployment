package ws

type MessageType string

const (
	Heartbeat          MessageType = "heartbeat"
	Shutdown           MessageType = "shutdown"
	Attestation        MessageType = "attestation"
	RequestAttestation MessageType = "request_attestation"
	Register           MessageType = "register"
	Error              MessageType = "error"
	Ack                MessageType = "ack"
	ShellExec          MessageType = "shell_exec"
	ShellResult        MessageType = "shell_result"
)

type Message struct {
	Type      MessageType `json:"type"`
	Payload   string      `json:"payload,omitempty"`
	AgentType string      `json:"agent_type,omitempty"`
	RequestID string      `json:"request_id,omitempty"`
}
