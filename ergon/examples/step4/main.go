// Step 4: a chat that remembers. Type a question, press Enter. Ctrl-D to quit.
//
//	go run ./examples/step4 -provider openai -model gpt-4o-mini
//	go run ./examples/step4 -provider anthropic -model claude-opus-5
package main

import (
	"bufio"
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
	if *model == "" {
		fmt.Fprintln(os.Stderr, "usage: step4 -provider anthropic|openai -model NAME")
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

	chat := &ergon.Session{Model: m, System: "You are helpful. Answer in a few sentences."}

	in := bufio.NewScanner(os.Stdin)
	for fmt.Print("you> "); in.Scan(); fmt.Print("you> ") {
		question := strings.TrimSpace(in.Text())
		if question == "" {
			continue
		}
		for piece, err := range chat.Stream(context.Background(), question) {
			if err != nil {
				fmt.Fprintln(os.Stderr, "\nerror:", err)
				break
			}
			fmt.Print(piece)
		}
		fmt.Printf("\n(%d messages remembered)\n\n", len(chat.Messages()))
	}
	fmt.Println()
}
