# ergon

A Go-native agent framework, built one small step at a time. Each step is drawn
first, then built, so the drawing and the code always match:
[docs/ergon-so-far.png](docs/ergon-so-far.png).

## Steps

1. **One request** — a `Message` and the `ModelInput` that carries it. *Done.*
2. **Model** — send the request to Claude or OpenAI and get an answer. *Done.*
3. **Streaming** — see the answer arrive piece by piece. *Done.*
4. **Memory** — the second question remembers the first. *Done.*
5. **Compaction** — choose what to send when a conversation gets long. *Done: last N rounds, or a summary once it gets long.*
6. **Events** — tell the caller what is happening.
7. **Tools** — let the model do things.

## Try it

```bash
cd ergon                         # go.mod and all the code live here

go run ./examples/step1          # no key needed: builds a ModelInput and prints it

export ANTHROPIC_API_KEY=...
go run ./examples/step2 -provider anthropic -model claude-opus-5 "what is Go?"

export OPENAI_API_KEY=...
go run ./examples/step2 -provider openai -model <an OpenAI model> "what is Go?"

go run ./examples/step3 ...      # same flags: prints the answer as it arrives

go run ./examples/step4 -provider openai -model gpt-4o-mini    # a chat that remembers

go run ./examples/step5 -provider openai -model gpt-4o-mini -compact last -keep 1      # forgets
go run ./examples/step5 -provider openai -model gpt-4o-mini -compact long -keep 1 -max-tokens 150   # remembers, from a summary
```

## Using it

```go
var m ergon.Model = anthropic.Claude{ID: "claude-opus-5"} // or openai.Chat{ID: "..."}

answer, err := m.Ask(ctx, ergon.ModelInput{
    System:   "You are helpful.",
    Messages: []ergon.Message{{Role: ergon.RoleUser, Text: "what is Go?"}},
})

for piece, err := range m.Stream(ctx, in) { // or piece by piece
    if err != nil {
        break
    }
    fmt.Print(piece)
}
```

A `Session` keeps the conversation and sends it again with each question:

```go
chat := &ergon.Session{Model: m, System: "You are helpful."}

chat.Ask(ctx, "what is Go?")
chat.Ask(ctx, "who made it?") // it knows what "it" means
```

A `Compactor` chooses how much of the conversation is sent. Nothing is deleted
from the session:

```go
chat.Compactor = compactors.LastRounds{N: 4} // the last 4 rounds, like agno

// everything, until it is about 8000 tokens; then a summary and the last 4 rounds, like pi
chat.Compactor = compactors.SummarizeWhenLong{Model: m, Keep: 4, MaxTokens: 8000}
```

The summary belongs to the session: `chat.Summary()`.

## Layout

```
ergon/                  the Go module: go.mod and all the code
  message.go            Role, Message and ModelInput
  model.go              the Model interface
  session.go            Session: a conversation that remembers
  compactor.go          the Compactor interface, and Summary
  models/anthropic/     Claude
  models/openai/        Chat
  compactors/           LastRounds, SummarizeWhenLong
  examples/             step1 to step5
docs/                   the drawing
```

Import it as `github.com/GunjanPatel359/ergon/ergon`.

Older, larger versions are kept at the git tags `chat-v1` and `with-tools`.
