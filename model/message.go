package model

import (
	"encoding/json"
	"fmt"
	"slices"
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
	BlockThinking
	BlockToolUse
	BlockToolResult
	BlockImage
)

var blockKindNames = []string{"text", "thinking", "tool_use", "tool_result", "image"}

func (k BlockKind) String() string {
	if int(k) < len(blockKindNames) {
		return blockKindNames[k]
	}
	return fmt.Sprintf("BlockKind(%d)", uint8(k))
}

// MarshalJSON writes the kind as a snake_case name, so a stored conversation
// keeps its meaning when a new kind is added to the list.
func (k BlockKind) MarshalJSON() ([]byte, error) {
	if int(k) >= len(blockKindNames) {
		return nil, fmt.Errorf("model: unknown block kind %d", uint8(k))
	}
	return json.Marshal(k.String())
}

// UnmarshalJSON reads a snake_case name and rejects anything it does not know,
// rather than silently defaulting to the zero kind.
func (k *BlockKind) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	i := slices.Index(blockKindNames, s)
	if i < 0 {
		return fmt.Errorf("model: unknown block kind %q", s)
	}
	*k = BlockKind(i)
	return nil
}

// Block is one piece of a message. Which fields matter depends on Kind.
type Block struct {
	Kind BlockKind `json:"kind"`

	Text string `json:"text,omitempty"`

	// Signature is the provider's opaque attestation of a thinking block. It
	// must be sent back verbatim or reasoning models reject the conversation.
	Signature string `json:"signature,omitempty"`

	ID      string          `json:"id,omitempty"`
	Name    string          `json:"name,omitempty"`
	Args    json.RawMessage `json:"args,omitempty"`
	Content string          `json:"content,omitempty"`
	IsError bool            `json:"is_error,omitempty"`

	MediaType string `json:"media_type,omitempty"`
	Data      []byte `json:"data,omitempty"`
}

// Message is one turn of a conversation.
type Message struct {
	Role   Role    `json:"role"`
	Blocks []Block `json:"blocks"`
}

// Text joins the text blocks, ignoring thinking, tool and image blocks.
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
