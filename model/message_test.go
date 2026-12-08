package model

import "testing"

func TestTextConcatenatesOnlyTextBlocks(t *testing.T) {
	m := Message{Role: RoleAssistant, Blocks: []Block{
		{Kind: BlockToolUse, ID: "c1", Name: "noise"},
		{Kind: BlockText, Text: "Hello "},
		{Kind: BlockText, Text: "world"},
	}}
	if got := m.Text(); got != "Hello world" {
		t.Fatalf("Text() = %q, want %q", got, "Hello world")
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
