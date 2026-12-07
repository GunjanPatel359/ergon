// Command live runs the same agent against the real Claude API.
//
//	export ANTHROPIC_API_KEY=sk-ant-...
//	go run ./docs/examples/live "how many words are in this question?"
//
// The only difference from ./docs/examples/basic is the Provider line.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/GunjanPatel359/ergon/agent"
	"github.com/GunjanPatel359/ergon/provider/anthropic"
	"github.com/GunjanPatel359/ergon/tool"
)

type countArgs struct {
	Text string `json:"text" jsonschema:"the text whose words to count"`
}

func main() {
	if os.Getenv("ANTHROPIC_API_KEY") == "" {
		fmt.Fprintln(os.Stderr, "set ANTHROPIC_API_KEY first")
		os.Exit(1)
	}

	question := strings.Join(os.Args[1:], " ")
	if question == "" {
		question = "Count the words in this sentence, then tell me the number."
	}

	wordCount := tool.New("word_count", "Count the words in some text.", tool.ClassRead,
		func(_ context.Context, a countArgs) (string, error) {
			return fmt.Sprintf("%d words", len(strings.Fields(a.Text))), nil
		})

	a := agent.New(agent.Config{
		Provider: anthropic.New(), // <- the only line that differs from the scripted example
		Tools:    tool.NewRegistry(tool.ReadOnly{}, wordCount),
		System:   "You are terse. Use your tools rather than guessing.",
		MaxSteps: 5,
	})

	fmt.Printf("you: %s\n\n", question)

	for e := range a.Run(context.Background(), question) {
		switch e.Kind {
		case agent.TextDelta:
			fmt.Print(e.Text)

		case agent.ToolCallStarted:
			fmt.Printf("\n[calls %s(%s)]\n", e.Call.Name, e.Call.Args)

		case agent.ToolCallFinished:
			mark := "->"
			if e.IsError {
				mark = "!!"
			}
			fmt.Printf("[%s %s]\n", mark, e.Result)

		case agent.RunFinished:
			fmt.Printf("\n\n[done in %d steps, %d in / %d out tokens]\n",
				e.Step, e.Usage.InputTokens, e.Usage.OutputTokens)

		case agent.RunError:
			fmt.Fprintf(os.Stderr, "\n\nerror: %v\n", e.Err)
			os.Exit(1)

		case agent.RunCancelled:
			fmt.Fprintln(os.Stderr, "\n\ncancelled")
		}
	}
}
