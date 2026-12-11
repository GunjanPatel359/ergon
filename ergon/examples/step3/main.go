// Step 3: ask one real question and print the answer as it arrives.
//
//	export ANTHROPIC_API_KEY=...
//	go run ./examples/step3 -provider anthropic -model claude-opus-5 "what is Go?"
//
//	export OPENAI_API_KEY=...
//	go run ./examples/step3 -provider openai -model <an OpenAI model> "what is Go?"
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/GunjanPatel359/ergon/ergon"
	"github.com/GunjanPatel359/ergon/ergon/models/anthropic"
	"github.com/GunjanPatel359/ergon/ergon/models/openai"
)

func main() {
	name := flag.String("provider", "anthropic", "anthropic or openai")
	model := flag.String("model", "", "the model name, as that company spells it")
	flag.Parse()
	question := strings.Join(flag.Args(), " ")
	if *model == "" || question == "" {
		fmt.Fprintln(os.Stderr, `usage: step3 -provider anthropic|openai -model NAME "your question"`)
		os.Exit(2)
	}

	var m ergon.Model
	switch *name {
	case "anthropic":
		m = anthropic.Claude{ID: *model, MaxTokens: 1024}
	case "openai":
		m = openai.Chat{ID: *model, MaxTokens: 1024}
	default:
		fmt.Fprintln(os.Stderr, "unknown provider:", *name)
		os.Exit(2)
	}

	in := ergon.ModelInput{
		System:   "You are helpful. Answer in a few sentences.",
		Messages: []ergon.Message{{Role: ergon.RoleUser, Text: question}},
	}

	for piece, err := range m.Stream(context.Background(), in) {
		if err != nil {
			fmt.Fprintln(os.Stderr, "\nerror:", err)
			os.Exit(1)
		}
		fmt.Print(piece)
	}
	fmt.Println()
}
