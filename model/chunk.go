package model

import "fmt"

// Usage is what a turn cost.
type Usage struct {
	InputTokens  int
	OutputTokens int
}

// ChunkKind is what a streamed Chunk carries.
type ChunkKind uint8

// The kinds of chunk a provider stream can carry.
const (
	ChunkText ChunkKind = iota
	ChunkDone
	ChunkError
)

var chunkKindNames = []string{"text", "done", "error"}

func (k ChunkKind) String() string {
	if int(k) < len(chunkKindNames) {
		return chunkKindNames[k]
	}
	return fmt.Sprintf("ChunkKind(%d)", uint8(k))
}

// Chunk is one event in a provider stream. A stream ends with either ChunkDone,
// carrying the turn's usage, or ChunkError, carrying the reason it could not
// finish. A stream that ends with neither is truncated and the consumer must
// treat it as a failure.
type Chunk struct {
	Kind  ChunkKind
	Text  string // ChunkText
	Usage Usage  // ChunkDone
	Err   error  // ChunkError
}
