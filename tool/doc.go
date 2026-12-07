// Package tool turns typed Go functions into tools a model can call.
//
// [New] reflects a tool's JSON Schema from its argument struct, so no schema is
// written by hand, and decodes the model's arguments back into that struct
// before the handler runs. Malformed arguments and a panicking handler both
// become errors the model can read and retry against, because neither should be
// able to end a run.
//
// Authority is explicit. Every tool states what it does — [ClassRead],
// [ClassWrite] or [ClassExec] — as a required argument to [New], and a [Gate]
// decides centrally what may run. [Registry.Call] is the only route to a
// handler, so nothing bypasses the gate.
//
// The files divide by topic:
//
//	tool.go      what a tool is, and how a Go function becomes one
//	gate.go      what a tool does, and who may run it
//	registry.go  the set of tools one run may use
//	schema.go    a Go struct becomes a schema a strict provider will accept
package tool
