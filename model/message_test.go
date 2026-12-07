package model

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestTextConcatenatesOnlyTextBlocks(t *testing.T) {
	m := Message{Role: RoleAssistant, Blocks: []Block{
		{Kind: BlockThinking, Text: "hmm", Signature: "sig-1"},
		{Kind: BlockText, Text: "Hello "},
		{Kind: BlockText, Text: "world"},
	}}
	if got := m.Text(); got != "Hello world" {
		t.Fatalf("Text() = %q, want %q", got, "Hello world")
	}
}

func TestThinkingSignatureSurvivesRoundTrip(t *testing.T) {
	in := Message{Role: RoleAssistant, Blocks: []Block{
		{Kind: BlockThinking, Text: "step one", Signature: "abc123"},
	}}

	b, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out Message
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(out.Blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(out.Blocks))
	}
	got := out.Blocks[0]
	if got.Kind != BlockThinking || got.Text != "step one" || got.Signature != "abc123" {
		t.Fatalf("round trip lost thinking block: %+v", got)
	}
}

func TestBlockKindMarshalsAsName(t *testing.T) {
	b, err := json.Marshal(Block{Kind: BlockToolUse})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !bytes.Contains(b, []byte(`"tool_use"`)) {
		t.Fatalf("BlockKind marshalled as a number, not a name: %s", b)
	}
}

func TestToolResultHelper(t *testing.T) {
	m := ToolResult("call-9", "boom", true)

	if m.Role != RoleTool {
		t.Fatalf("Role = %q, want %q", m.Role, RoleTool)
	}
	if len(m.Blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(m.Blocks))
	}
	got := m.Blocks[0]
	if got.Kind != BlockToolResult || got.ID != "call-9" || got.Content != "boom" || !got.IsError {
		t.Fatalf("got %+v", got)
	}
}

func TestTextHelpersBuildOneTextBlock(t *testing.T) {
	u := UserText("ping")
	if u.Role != RoleUser || len(u.Blocks) != 1 || u.Blocks[0].Kind != BlockText || u.Blocks[0].Text != "ping" {
		t.Fatalf("UserText: got %+v", u)
	}

	a := AssistantText("pong")
	if a.Role != RoleAssistant || len(a.Blocks) != 1 || a.Blocks[0].Kind != BlockText || a.Blocks[0].Text != "pong" {
		t.Fatalf("AssistantText: got %+v", a)
	}
}
