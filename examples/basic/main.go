// Command basic runs a two-turn conversation against a scripted model, so it
// needs no API key and gives the same output every time.
//
//	go run ./examples/basic
package main

import (
	"context"
	"fmt"

	"github.com/GunjanPatel359/ergon/agent"
	"github.com/GunjanPatel359/ergon/model"
)

func main() {
	chat := agent.New(agent.Config{
		Provider: &model.Fake{
			Replies:   []string{"Hello! I am a scripted model.", "You said: hi there."},
			ChunkSize: 6,
		},
	}).NewSession()

	for _, line := range []string{"hi there", "what did I just say?"} {
		fmt.Printf("you> %s\n", line)

		for e := range chat.Send(context.Background(), line) {
			switch e.Kind {
			case agent.TextDelta:
				fmt.Printf("  delta %q\n", e.Text)
			case agent.RunFinished:
				fmt.Printf("  finished: %s\n", e.Output)
			case agent.RunError:
				fmt.Printf("  error: %v\n", e.Err)
			}
		}
		fmt.Printf("  (%d messages remembered)\n\n", len(chat.Messages()))
	}
}
