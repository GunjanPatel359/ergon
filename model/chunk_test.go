package model

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
)

func TestChunkKindErrorMarshalsAsName(t *testing.T) {
	b, err := json.Marshal(Chunk{Kind: ChunkError})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !bytes.Contains(b, []byte(`"error"`)) {
		t.Fatalf("ChunkError did not marshal as a name: %s", b)
	}
}

func TestChunkErrorCarriesTheCause(t *testing.T) {
	cause := errors.New("connection reset")
	c := Chunk{Kind: ChunkError, Err: cause}

	if !errors.Is(c.Err, cause) {
		t.Fatalf("Err = %v, want the original cause", c.Err)
	}
}
