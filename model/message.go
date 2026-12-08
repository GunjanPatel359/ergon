package model

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Role is who a message is from.
type Role string

// The roles a message can take. A tool result is RoleTool here; mapping it
// onto whatever a provider expects is the provider's job.
const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// BlockKind is what a Block carries.
type BlockKind uint8

// The kinds of content a Block can hold.
const (
	BlockText BlockKind = iota
	BlockToolUse
	BlockToolResult
)

var blockKindNames = []string{"text", "tool_use", "tool_result"}

func (k BlockKind) String() string {
	if int(k) < len(blockKindNames) {
		return blockKindNames[k]
	}
	return fmt.Sprintf("BlockKind(%d)", uint8(k))
}

// Block is one piece of a message. Which fields matter depends on Kind.
type Block struct {
	Kind BlockKind `json:"kind"`
	Text string    `json:"text,omitempty"`

	ID      string          `json:"id,omitempty"`
	Name    string          `json:"name,omitempty"`
	Args    json.RawMessage `json:"args,omitempty"`
	Content string          `json:"content,omitempty"`
	IsError bool            `json:"is_error,omitempty"`
}

// Message is one turn of a conversation.
type Message struct {
	Role   Role    `json:"role"`
	Blocks []Block `json:"blocks"`
}

// Text joins the text blocks, ignoring tool blocks.
func (m Message) Text() string {
	var sb strings.Builder
	for _, b := range m.Blocks {
		if b.Kind == BlockText {
			sb.WriteString(b.Text)
		}
	}
	return sb.String()
}

// UserText is a user message of one text block.
func UserText(s string) Message {
	return Message{Role: RoleUser, Blocks: []Block{{Kind: BlockText, Text: s}}}
}

// AssistantText is an assistant message of one text block.
func AssistantText(s string) Message {
	return Message{Role: RoleAssistant, Blocks: []Block{{Kind: BlockText, Text: s}}}
}

// ToolResult is the answer to one tool call, addressed by the call's id.
func ToolResult(callID, content string, isErr bool) Message {
	return Message{Role: RoleTool, Blocks: []Block{{
		Kind:    BlockToolResult,
		ID:      callID,
		Content: content,
		IsError: isErr,
	}}}
}
