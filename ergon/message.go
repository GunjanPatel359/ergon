// Package ergon is a Go-native agent framework.
package ergon

// Role says who wrote a Message.
type Role string

// The two roles.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one thing said in a conversation.
type Message struct {
	Role  Role
	Text  string
	Usage Usage // what an answer cost; zero for a question
}

// ModelInput is what a Model reads for one answer.
type ModelInput struct {
	System   string    // standing instructions
	Messages []Message // oldest first
}
