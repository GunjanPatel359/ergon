// Command chat is a real multi-turn conversation with Claude, on the terminal.
//
//	export ANTHROPIC_API_KEY=sk-ant-...
//	go run ./examples/chat
//
// Type a message and press enter. Ctrl-C stops the answer in progress; "exit",
// "quit" or Ctrl-D ends the chat.
package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/GunjanPatel359/ergon/agent"
	"github.com/GunjanPatel359/ergon/provider/anthropic"
)

func main() {
	if os.Getenv("ANTHROPIC_API_KEY") == "" {
		fmt.Fprintln(os.Stderr, "set ANTHROPIC_API_KEY first")
		os.Exit(1)
	}

	chat := agent.New(agent.Config{
		Provider: anthropic.New(),
		System:   "You are a concise assistant.",
	}).NewSession()

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)

	fmt.Print("ergon chat — ctrl-c stops an answer, ctrl-d or \"exit\" quits\n\n")
	in := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("you> ")
		if !in.Scan() {
			fmt.Println()
			return
		}
		line := strings.TrimSpace(in.Text())
		if line == "" {
			continue
		}
		if line == "exit" || line == "quit" {
			return
		}

		say(chat, interrupt, line)
	}
}

// say runs one turn, printing it as it arrives. Ctrl-C cancels this turn only.
func say(chat *agent.Session, interrupt <-chan os.Signal, line string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-interrupt:
			cancel()
		case <-done:
		}
	}()

	for e := range chat.Send(ctx, line) {
		switch e.Kind {
		case agent.TextDelta:
			fmt.Print(e.Text)

		case agent.RunFinished:
			fmt.Printf("\n\n  (%d in / %d out tokens, %d messages remembered)\n\n",
				e.Usage.InputTokens, e.Usage.OutputTokens, len(chat.Messages()))

		case agent.RunError:
			fmt.Fprintf(os.Stderr, "\n\n  error: %v\n\n", e.Err)

		case agent.RunCancelled:
			fmt.Fprint(os.Stderr, "\n\n  (stopped; that turn was not remembered)\n\n")
		}
	}
}
