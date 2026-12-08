// Package model is the provider seam: the vocabulary that every model backend
// and the run loop share.
//
// A conversation is a list of [Message], and a message is a list of [Block]
// rather than a string, because a turn can carry a tool call and its result
// beside the text. Kinds arrive as the features that emit them need them.
//
// Every provider streams. [Provider.Stream] returns a channel of [Chunk], and a
// backend that cannot stream returns a stream of one chunk, so there is no
// second code path to drift out of step.
//
// The files divide by topic:
//
//	message.go   what a conversation is: roles, blocks, messages
//	provider.go  what a model backend must implement, and what it is asked
//	chunk.go     what a stream carries back, and what the turn cost
//	toolcall.go  how a model asks for a tool, and how tools are described to it
//	fake.go      a scripted provider, which is what the test suite runs against
package model
