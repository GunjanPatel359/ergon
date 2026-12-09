// Package anthropic implements [model.Provider] against the Claude Messages
// API, using Anthropic's official Go SDK so the wire format stays their
// problem.
//
// [Client.Stream] pulls the first event synchronously, so an HTTP-level failure
// such as a 401 or a 429 is returned as an error rather than becoming a channel
// that closes with nothing in it. A failure after the stream has started
// arrives as a [model.ChunkError].
//
// The files divide by topic:
//
//	anthropic.go  the client, and the event stream it pumps
//	request.go    our Request mapped onto the SDK's
package anthropic
