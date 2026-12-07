// Command basic shows the agent loop end to end against a scripted provider,
// so the run is deterministic and needs no API key.
//
// It runs the same conversation twice: once with every tool allowed, once
// read-only, to show a denied call being handed back to the model instead of
// failing the run.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/GunjanPatel359/ergon/agent"
	"github.com/GunjanPatel359/ergon/model"
	"github.com/GunjanPatel359/ergon/tool"
)

type countArgs struct {
	Text string `json:"text" jsonschema:"the text whose words to count"`
}

type noteArgs struct {
	Name string `json:"name" jsonschema:"file name to write under"`
	Body string `json:"body" jsonschema:"what to write"`
}

func tools() []tool.Tool {
	return []tool.Tool{
		tool.New("word_count", "Count the words in some text.", tool.ClassRead,
			func(_ context.Context, a countArgs) (string, error) {
				return fmt.Sprintf("%d words", len(strings.Fields(a.Text))), nil
			}),

		tool.New("save_note", "Write a note to disk.", tool.ClassWrite,
			func(_ context.Context, a noteArgs) (string, error) {
				return fmt.Sprintf("wrote %d bytes to %s", len(a.Body), a.Name), nil
			}),
	}
}

const sentence = "go is fast and concurrent and very clean"

// script is what the model "says". Turn one counts the words, turn two tries to
// save a note, turn three answers.
func script() *model.Fake {
	return &model.Fake{
		ChunkSize: 12,
		Turns: []model.Turn{
			{
				Text:      "Let me count those words.",
				ToolCalls: []model.ToolCall{model.Call("c1", "word_count", countArgs{Text: sentence})},
			},
			{
				Text:      "Now I'll save that for you.",
				ToolCalls: []model.ToolCall{model.Call("c2", "save_note", noteArgs{Name: "count.txt", Body: "eight"})},
			},
			{Text: "Done — the sentence has eight words."},
		},
	}
}

func main() {
	fmt.Println("── what the model is told the tools are ──")
	reg := tool.NewRegistry(tool.AllowAll{}, tools()...)
	for _, d := range reg.Defs() {
		schema, _ := json.Marshal(d.Parameters)
		fmt.Printf("  %-12s %s\n               %s\n", d.Name, d.Description, schema)
	}

	run("every tool allowed", tool.AllowAll{})
	run("read-only", tool.ReadOnly{})
}

func run(label string, gate tool.Gate) {
	fmt.Printf("\n── run: %s ──\n", label)

	a := agent.New(agent.Config{
		Provider: script(),
		Tools:    tool.NewRegistry(gate, tools()...),
		System:   "You are terse.",
		MaxSteps: 5,
	})

	var text strings.Builder
	for e := range a.Run(context.Background(), "How many words in: "+sentence+"? Save the answer.") {
		switch e.Kind {
		case agent.RunStarted:
			fmt.Println("  run started")

		case agent.TextDelta:
			text.WriteString(e.Text)

		case agent.ToolCallStarted:
			if s := strings.TrimSpace(text.String()); s != "" {
				fmt.Printf("  step %d  model: %s\n", e.Step, s)
				text.Reset()
			}
			fmt.Printf("  step %d  calls %s(%s)\n", e.Step, e.Call.Name, e.Call.Args)

		case agent.ToolCallFinished:
			status := "->"
			if e.IsError {
				status = "!!"
			}
			fmt.Printf("  step %d  %s %s\n", e.Step, status, e.Result)

		case agent.RunFinished:
			fmt.Printf("  finished in %d steps: %s\n", e.Step, e.Output)

		case agent.RunError:
			fmt.Printf("  error: %v\n", e.Err)
			os.Exit(1)

		case agent.RunCancelled:
			fmt.Println("  cancelled")
		}
	}
}
