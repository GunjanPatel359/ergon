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
	"time"

	"github.com/GunjanPatel359/ergon/agent"
	"github.com/GunjanPatel359/ergon/provider/anthropic"
	"github.com/GunjanPatel359/ergon/tool"
)

type countArgs struct {
	Text string `json:"text" jsonschema:"the text whose words to count"`
}

type clockArgs struct{}

func tools() *tool.Registry {
	wordCount := tool.New("word_count", "Count the words in some text.", tool.ClassRead,
		func(_ context.Context, a countArgs) (string, error) {
			return fmt.Sprintf("%d words", len(strings.Fields(a.Text))), nil
		})

	now := tool.New("now", "The current date and time.", tool.ClassRead,
		func(_ context.Context, _ clockArgs) (string, error) {
			return time.Now().Format(time.RFC1123), nil
		})

	return tool.NewRegistry(tool.ReadOnly{}, wordCount, now)
}

func main() {
	if os.Getenv("ANTHROPIC_API_KEY") == "" {
		fmt.Fprintln(os.Stderr, "set ANTHROPIC_API_KEY first")
		os.Exit(1)
	}

	chat := agent.New(agent.Config{
		Provider: anthropic.New(),
		Tools:    tools(),
		System:   "You are a concise assistant. Use your tools rather than guessing.",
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

		case agent.ToolCallStarted:
			fmt.Printf("\n  [%s %s]\n", e.Call.Name, e.Call.Args)

		case agent.ToolCallFinished:
			mark := "->"
			if e.IsError {
				mark = "!!"
			}
			fmt.Printf("  [%s %s]\n", mark, e.Result)

		case agent.RunFinished:
			fmt.Printf("\n\n  (%d in / %d out tokens, %d turns remembered)\n\n",
				e.Usage.InputTokens, e.Usage.OutputTokens, len(chat.Messages()))

		case agent.RunError:
			fmt.Fprintf(os.Stderr, "\n\n  error: %v\n\n", e.Err)

		case agent.RunCancelled:
			fmt.Fprint(os.Stderr, "\n\n  (stopped; that turn was not remembered)\n\n")
		}
	}
}
