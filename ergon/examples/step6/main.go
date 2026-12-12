// Step 6: the chat from step 5, showing every event and the tokens used.
//
//	go run ./examples/step6 -provider openai -model gpt-4o-mini -compact long -keep 1 -max-tokens 150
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
		fmt.Fprintln(os.Stderr, "usage: step6 -provider anthropic|openai -model NAME")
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
			switch ev.Kind {
			case ergon.EventStarted:
				fmt.Println("[started]")
			case ergon.EventSummarised:
				fmt.Printf("[summarised the first %d messages, for %d tokens in and %d out: %s]\n", ev.Summary.Covers, ev.Summary.Usage.Input, ev.Summary.Usage.Output, ev.Summary.Text)
			case ergon.EventText:
				fmt.Print(ev.Text)
			case ergon.EventDone:
				fmt.Printf("\n[done: %d tokens in, %d from cache, %d out]\n", ev.Usage.Input, ev.Usage.CacheRead, ev.Usage.Output)
			}
		}
		total := chat.Usage()
		fmt.Printf("(%d messages remembered; %d tokens in, %d from cache and %d out so far)\n\n", len(chat.Messages()), total.Input, total.CacheRead, total.Output)
	}
	fmt.Println()
}
