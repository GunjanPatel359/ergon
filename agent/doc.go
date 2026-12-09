// Package agent runs a conversation against a model and streams what happens.
//
// [Agent.Run] asks one question. [Session] is a conversation that remembers:
// each [Session.Send] continues where the last one left off. Both return a
// channel of [Event] that always ends with exactly one of RunFinished, RunError
// or RunCancelled.
//
// The files divide by topic:
//
//	agent.go    how an agent is built
//	run.go      one turn: ask the model, stream the answer
//	session.go  a conversation that remembers
//	event.go    what a turn emits
package agent
