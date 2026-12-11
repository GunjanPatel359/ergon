// Package ergon is a Go-native agent framework, built one small step at a time.
// The drawing in docs/ shows how the pieces fit.
package ergon

// Role says who wrote a Message.
type Role string

// The only two roles: you, and the model.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one thing said in a conversation.
type Message struct {
	Role Role   // who said it
	Text string // what they said
}

// ModelInput is everything a Model reads for one answer. A Session builds one
// for each question; it is not what the user typed.
type ModelInput struct {
	System   string    // standing instructions, the same every time
	Messages []Message // the conversation so far, oldest first
}
