package tool

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type echoArgs struct {
	Word  string `json:"word"`
	Times int    `json:"times,omitempty"`
}

func TestNewDecodesArgsIntoTheTypedStruct(t *testing.T) {
	var got echoArgs
	tl := New("echo", "repeat a word", ClassRead,
		func(_ context.Context, a echoArgs) (string, error) {
			got = a
			return strings.Repeat(a.Word+" ", max(a.Times, 1)), nil
		})

	out, err := tl.Handler(context.Background(), json.RawMessage(`{"word":"hi","times":2}`))
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	if got.Word != "hi" || got.Times != 2 {
		t.Fatalf("handler saw %+v, want {hi 2}", got)
	}
	if out != "hi hi " {
		t.Fatalf("output = %q", out)
	}
}

func TestHandlerTreatsAbsentArgsAsTheZeroStruct(t *testing.T) {
	tl := New("ping", "", ClassRead,
		func(_ context.Context, a noArgs) (string, error) { return "pong", nil })

	out, err := tl.Handler(context.Background(), nil)
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	if out != "pong" {
		t.Fatalf("output = %q, want %q", out, "pong")
	}
}

func TestHandlerReportsMalformedJSONAsAnError(t *testing.T) {
	tl := New("echo", "", ClassRead,
		func(_ context.Context, a echoArgs) (string, error) {
			t.Fatal("handler must not run on malformed arguments")
			return "", nil
		})

	_, err := tl.Handler(context.Background(), json.RawMessage(`{"word":`))
	if err == nil {
		t.Fatal("want an error the model can retry against, got nil")
	}
	if !strings.Contains(err.Error(), "echo") {
		t.Fatalf("error should name the tool so the model knows what to fix: %v", err)
	}
}

func TestHandlerTurnsAPanicIntoAnError(t *testing.T) {
	tl := New("boom", "", ClassExec,
		func(_ context.Context, a noArgs) (string, error) { panic("handler exploded") })

	_, err := tl.Handler(context.Background(), nil)
	if err == nil {
		t.Fatal("a panicking handler must not take the process down, and must surface as an error")
	}
	if !strings.Contains(err.Error(), "handler exploded") {
		t.Fatalf("error should carry the panic value: %v", err)
	}
}

func TestDefExposesNameDescriptionAndSchema(t *testing.T) {
	tl := New("probe", "probe a host", ClassRead,
		func(_ context.Context, a probeArgs) (string, error) { return "", nil })

	def := tl.Def()
	if def.Name != "probe" || def.Description != "probe a host" {
		t.Fatalf("def = %+v", def)
	}
	if def.Parameters["type"] != "object" {
		t.Fatalf("parameters = %#v", def.Parameters)
	}
}
