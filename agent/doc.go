// Package agent drives the conversation between a model and its tools.
//
// [Agent.Run] streams what happens as typed events on a channel. A run always
// ends with exactly one of [RunFinished], [RunError] or [RunCancelled], and the
// caller must read until the channel closes; cancelling the context stops the
// work promptly, but the terminal event is still delivered.
//
// A tool call that is unknown, refused by the gate, panics, or arrives with
// malformed arguments becomes a tool result the model can read and correct
// itself against. A bad call is not a failed run. A model that would call tools
// forever is bounded by [Config.MaxSteps].
//
// The files divide by topic:
//
//	agent.go  how an agent is built and configured
//	run.go    the loop: ask the model, run its tools, ask again
//	event.go  what the loop emits
package agent
