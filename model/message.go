package model

// Role is who a message is from.
type Role string

// The two sides of a conversation.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one turn of a conversation.
type Message struct {
	Role Role
	Text string
}

// UserText is a message from the user.
func UserText(s string) Message { return Message{Role: RoleUser, Text: s} }

// AssistantText is a message from the model.
func AssistantText(s string) Message { return Message{Role: RoleAssistant, Text: s} }
