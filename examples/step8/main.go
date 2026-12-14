// Step 8: the chat from step 6, kept in a SQLite file across runs.
//
//	go run ./examples/step8 -provider openai -model gpt-4o-mini -compact long -keep 1 -max-tokens 150 -db chat.db -session demo
//
// Stop it, run it again with the same -db and -session, and it carries on.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/GunjanPatel359/ergon/compactors"
	"github.com/GunjanPatel359/ergon/ergon"
	"github.com/GunjanPatel359/ergon/models/anthropic"
	"github.com/GunjanPatel359/ergon/models/openai"
	"github.com/GunjanPatel359/ergon/storages/sqlite"
)

func main() {
	name := flag.String("provider", "anthropic", "anthropic or openai")
	model := flag.String("model", "", "the model name, as that company spells it")
	compact := flag.String("compact", "last", "last or long")
	keep := flag.Int("keep", 2, "recent rounds sent word for word")
	maxTokens := flag.Int("max-tokens", 2000, "for long: summarise once what is sent passes this")
	cache := flag.Bool("cache", true, "anthropic only: reuse the prompt across questions")
	db := flag.String("db", "ergon.db", "the SQLite file that keeps the chat across runs")
	session := flag.String("session", "chat-1", "which conversation in the file to continue")
	flag.Parse()
	if *model == "" {
		fmt.Fprintln(os.Stderr, "usage: step8 -provider anthropic|openai -model NAME")
		os.Exit(2)
	}

	var m ergon.Model
	switch *name {
	case "anthropic":
		m = anthropic.Claude{ID: *model, MaxTokens: 1024, Cache: *cache}
	case "openai":
		m = openai.Chat{ID: *model, MaxTokens: 1024}
	default:
		fmt.Fprintln(os.Stderr, "unknown provider:", *name)
		os.Exit(2)
	}

	m = ergon.Retry{Model: m} // step 9: a blip or rate limit is retried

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

	store, err := sqlite.Open(*db)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	defer func() { _ = store.Close() }()

	chat := &ergon.Session{
		Model:     m,
		System:    "You are helpful. Answer in a few sentences.",
		Compactor: c,
		Storage:   store,
		ID:        *session,
	}
	fmt.Printf("session %q in %s - stop and rerun to continue it\n", *session, *db)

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
		fmt.Printf("(%d messages loaded; %d tokens in, %d from cache and %d out over the session's life)\n\n", len(chat.Messages()), total.Input, total.CacheRead, total.Output)
	}
	fmt.Println()
}
