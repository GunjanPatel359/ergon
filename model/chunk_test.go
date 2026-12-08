package model

import (
	"errors"
	"testing"
)

func TestChunkErrorCarriesTheCause(t *testing.T) {
	cause := errors.New("connection reset")
	c := Chunk{Kind: ChunkError, Err: cause}

	if !errors.Is(c.Err, cause) {
		t.Fatalf("Err = %v, want the original cause", c.Err)
	}
}
