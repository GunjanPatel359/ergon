package agent

import (
	"fmt"

	"github.com/GunjanPatel359/ergon/model"
)

// EventKind is what happened. This is a deliberately small subset: agno has 37
// events, and the ones not here (reasoning, memory, hooks, compaction, pause
// and resume) arrive with the features that emit them.
type EventKind uint8

// The events a run can emit. Exactly one of RunFinished, RunError or
// RunCancelled is always last.
const (
	RunStarted EventKind = iota
	TextDelta
	ToolCallStarted
	ToolCallFinished
	RunFinished
	RunError
	RunCancelled
)

var eventKindNames = []string{
	"run_started", "text_delta", "tool_call_started",
	"tool_call_finished", "run_finished", "run_error", "run_cancelled",
}

func (k EventKind) String() string {
	if int(k) < len(eventKindNames) {
		return eventKindNames[k]
	}
	return fmt.Sprintf("EventKind(%d)", uint8(k))
}

// Event is one thing that happened during a run. Which fields are set depends
// on Kind; the rest are zero.
type Event struct {
	Kind EventKind `json:"kind"`
	Step int       `json:"step,omitempty"`

	Text string `json:"text,omitempty"` // TextDelta

	Call    *model.ToolCall `json:"call,omitempty"`     // ToolCallStarted, ToolCallFinished
	Result  string          `json:"result,omitempty"`   // ToolCallFinished
	IsError bool            `json:"is_error,omitempty"` // ToolCallFinished

	Output string      `json:"output,omitempty"` // RunFinished
	Usage  model.Usage `json:"usage,omitzero"`   // RunFinished

	Err error `json:"-"` // RunError
}
