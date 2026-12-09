// Command live asks the real Claude API one question.
//
//	export ANTHROPIC_API_KEY=sk-ant-...
//	go run ./examples/live "why is the sky blue?"
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/GunjanPatel359/ergon/agent"
	"github.com/GunjanPatel359/ergon/provider/anthropic"
)

func main() {
	if os.Getenv("ANTHROPIC_API_KEY") == "" {
		fmt.Fprintln(os.Stderr, "set ANTHROPIC_API_KEY first")
		os.Exit(1)
	}

	question := strings.Join(os.Args[1:], " ")
	if question == "" {
		question = "In one sentence, what is Go good at?"
	}

	a := agent.New(agent.Config{
		Provider: anthropic.New(),
		System:   "You are terse.",
	})

	fmt.Printf("you: %s\n\n", question)

	for e := range a.Run(context.Background(), question) {
		switch e.Kind {
		case agent.TextDelta:
			fmt.Print(e.Text)

		case agent.RunFinished:
			fmt.Printf("\n\n[%d in / %d out tokens]\n", e.Usage.InputTokens, e.Usage.OutputTokens)

		case agent.RunError:
			fmt.Fprintf(os.Stderr, "\n\nerror: %v\n", e.Err)
			os.Exit(1)

		case agent.RunCancelled:
			fmt.Fprintln(os.Stderr, "\n\ncancelled")
		}
	}
}
