// Package model is the provider seam: the vocabulary that every model backend
// and the agent share.
//
// A conversation is a list of [Message]. Every provider streams:
// [Provider.Stream] returns a channel of [Chunk], and a backend that cannot
// stream returns a stream of one chunk, so there is no second code path.
//
// The files divide by topic:
//
//	message.go   what a conversation is
//	provider.go  what a model backend must implement, and what it is asked
//	chunk.go     what a stream carries back, and what the turn cost
//	fake.go      a scripted provider, which is what the test suite runs against
package model
