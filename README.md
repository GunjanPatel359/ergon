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
6. **Events** — see what is happening, and what it cost. *Done.*
7. **Tools** — let the model do things.
8. **Storage** — the chat survives the program stopping. *Done.*
9. **Retries** — a rate limit or a network blip no longer kills the question. *Built, in review.*
10. **Caching and small hardenings** — Claude reuses the prompt across questions; Temperature; one question at a time. *Built, in review.*

## Try it

```bash

go run ./examples/step1          # no key needed: builds a ModelInput and prints it

export ANTHROPIC_API_KEY=...
go run ./examples/step2 -provider anthropic -model claude-opus-5 "what is Go?"

export OPENAI_API_KEY=...
go run ./examples/step2 -provider openai -model <an OpenAI model> "what is Go?"

go run ./examples/step3 ...      # same flags: prints the answer as it arrives

go run ./examples/step4 -provider openai -model gpt-4o-mini    # a chat that remembers

go run ./examples/step5 -provider openai -model gpt-4o-mini -compact last -keep 1      # forgets
go run ./examples/step5 -provider openai -model gpt-4o-mini -compact long -keep 1 -max-tokens 150   # remembers, from a summary

go run ./examples/step6 -provider openai -model gpt-4o-mini -compact long -keep 1 -max-tokens 150   # shows events and tokens

go run ./examples/step8 -provider openai -model gpt-4o-mini -compact long -keep 1 -max-tokens 150 -db chat.db -session demo
# stop it, run it again: the chat carries on from the SQLite file
```

## Using it

```go
var m ergon.Model = anthropic.Claude{ID: "claude-opus-5"} // or openai.Chat{ID: "..."}

answer, err := m.Ask(ctx, ergon.ModelInput{
    System:   "You are helpful.",
    Messages: []ergon.Message{{Role: ergon.RoleUser, Text: "what is Go?"}},
})

for ev, err := range m.Stream(ctx, in) { // or as it arrives
    if err != nil {
        break
    }
    fmt.Print(ev.Text)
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

`Stream` gives events, so you can see more than the text:

```go
for ev, err := range chat.Stream(ctx, "who made it?") {
    if err != nil {
        break // errors.Is(err, ergon.ErrCutOff) tells a cut-off answer apart
    }
    switch ev.Kind {
    case ergon.EventText:
        fmt.Print(ev.Text)
    case ergon.EventSummarised:
        fmt.Println("(summary updated)")
    case ergon.EventDone:
        fmt.Println(ev.Usage.Input, ev.Usage.Output) // real token counts
    }
}
```

`Ask` returns the same counts in `answer.Usage`, every answer in `chat.Messages()` keeps its own, and `chat.Usage()` is the total. Cached tokens are counted apart, in `CacheRead` and `CacheWrite`.

## Layout

```
go.mod                  at the repo root
ergon/                  the core package
  message.go            Role, Message and ModelInput
  model.go              the Model interface
  session.go            Session: a conversation that remembers
  compactor.go          the Compactor interface, and Summary
  event.go              Event, Usage and ErrCutOff
  storage.go            the Storage interface, Loaded and Tailer
models/anthropic/       Claude
models/openai/          Chat
compactors/             LastRounds, SummarizeWhenLong
storages/sqlite/        sessions in one SQLite file
examples/               step1 to step8
docs/                   the drawing
```

Import it as `github.com/GunjanPatel359/ergon/ergon`.

Older, larger versions are kept at the git tags `chat-v1` and `with-tools`.
