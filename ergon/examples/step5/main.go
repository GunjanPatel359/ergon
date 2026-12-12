// Step 5: a chat that remembers everything but chooses what to send.
//
//	go run ./examples/step5 -provider openai -model gpt-4o-mini -compact last -keep 1
//	go run ./examples/step5 -provider openai -model gpt-4o-mini -compact long -keep 1 -max-tokens 150
//
// Tell it your name, ask two other things, then ask your name. With "last" it
// has forgotten. With "long" it knows, from the summary.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/GunjanPatel359/ergon/ergon"
	"github.com/GunjanPatel359/ergon/ergon/compactors"
	"github.com/GunjanPatel359/ergon/ergon/models/anthropic"
	"github.com/GunjanPatel359/ergon/ergon/models/openai"
)

func main() {
	name := flag.String("provider", "anthropic", "anthropic or openai")
	model := flag.String("model", "", "the model name, as that company spells it")
	compact := flag.String("compact", "last", "last or long")
	keep := flag.Int("keep", 2, "recent rounds sent word for word")
	maxTokens := flag.Int("max-tokens", 2000, "for long: summarise once what is sent is estimated above this")
	flag.Parse()
	if *model == "" {
		fmt.Fprintln(os.Stderr, "usage: step5 -provider anthropic|openai -model NAME")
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

	var c ergon.Compactor
	switch *compact {
	case "last":
		c = compactors.LastRounds{N: *keep}
	case "long":
		c = compactors.SummarizeWhenLong{Model: m, Keep: *keep, MaxTokens: *maxTokens}
	default:
		fmt.Fprintln(os.Stderr, "unknown -compact:", *compact)
		os.Exit(2)
	}

	chat := &ergon.Session{
		Model:     m,
		System:    "You are helpful. Answer in a few sentences.",
		Compactor: c,
	}

	in := bufio.NewScanner(os.Stdin)
	for fmt.Print("you> "); in.Scan(); fmt.Print("you> ") {
		question := strings.TrimSpace(in.Text())
		if question == "" {
			continue
		}
		for ev, err := range chat.Stream(context.Background(), question) {
			if err != nil {
				fmt.Fprintln(os.Stderr, "\nerror:", err)
				break
			}
			fmt.Print(ev.Text)
		}
		fmt.Printf("\n(%d messages remembered", len(chat.Messages()))
		if sum := chat.Summary(); sum.Covers > 0 {
			fmt.Printf("; summary of the first %d messages: %s", sum.Covers, sum.Text)
		}
		fmt.Print(")\n\n")
	}
	fmt.Println()
}
