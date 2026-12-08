# ergon

A Go-native agent framework and runtime. Build an agent as a library, or run one
as a single static binary.

> **Status: pre-release, `v0.x`.** The API will break without notice until
> `v0.1.0`. Phase 1 is partly done: the provider seam, tools with permissions,
> and the run loop work; sessions, persistence and the HTTP runtime do not exist
> yet. See [the roadmap](docs/superpowers/plans/2026-12-05-phase-roadmap.md).

## Why

[agno](https://github.com/agno-agi/agno) is an excellent Python agent framework,
and it is the reference design for this project. ergon is not a port of it and is
not wire-compatible with it — it borrows the architecture and leaves the breadth
behind.

What Go buys, measured rather than claimed:

| | agno 3.3.0 (CPython 3.12) | ergon |
|---|---|---|
| Cold start | 0.4-7.5 s, depending on imports | effectively zero |
| Resident memory | 43.6 MB | 6.6 MB |
| Shipping artifact | ~1.1 GB virtualenv | a single static binary |
| Parallel runs | bounded by the GIL | one goroutine per run |

**What Go does not buy: faster answers.** Framework CPU time is measured in
microseconds against model calls of 1,000-5,000 ms. Anyone selling a Go agent
framework on inference speed is selling you nothing. The wins are cold start,
footprint, real concurrency and deployment.

## Install

```bash
go get github.com/GunjanPatel359/ergon
```

Go 1.27 or newer. `CGO_ENABLED=0` builds and tests clean, by policy.

## Try it without an API key

The scripted provider replays a conversation you write, so the loop is
deterministic and costs nothing:

```bash
make example        # or: go run ./examples/basic
```

It runs the same conversation twice — once with every tool allowed, once
read-only — so you can watch a denied tool call being handed back to the model
instead of failing the run:

```
step 1  calls word_count({"text":"go is fast and concurrent and very clean"})
step 1  -> 8 words
step 2  calls save_note({"name":"count.txt","body":"eight"})
step 2  !! denied: "save_note" is a write tool and this run is read-only
finished in 3 steps: Done - the sentence has eight words.
```

## Try it against Claude

One question:

```bash
export ANTHROPIC_API_KEY=sk-ant-...
go run ./examples/live "how many words are in this sentence?"
```

Or a conversation that remembers what you said:

```bash
go run ./examples/chat
```

## Using it

```go
type CountArgs struct {
    Text string `json:"text" jsonschema:"the text whose words to count"`
}

wordCount := tool.New("word_count", "Count the words in some text.", tool.ClassRead,
    func(ctx context.Context, a CountArgs) (string, error) {
        return fmt.Sprintf("%d words", len(strings.Fields(a.Text))), nil
    })

ag := agent.New(agent.Config{
    Provider: anthropic.New(),
    Tools:    tool.NewRegistry(tool.ReadOnly{}, wordCount),
    System:   "You are terse. Use your tools rather than guessing.",
})

for e := range ag.Run(ctx, "How many words in this question?") {
    switch e.Kind {
    case agent.TextDelta:
        fmt.Print(e.Text)
    case agent.ToolCallFinished:
        fmt.Printf("\n[%s -> %s]\n", e.Call.Name, e.Result)
    case agent.RunFinished:
        fmt.Printf("\n(%d in / %d out tokens)\n", e.Usage.InputTokens, e.Usage.OutputTokens)
    }
}
```

The schema the model sees is reflected from `CountArgs`. You never write JSON
Schema by hand.

## Design

Four ideas carry the rest.

**Tool authority is mandatory and central.** Every tool declares a `Class` —
`ClassRead`, `ClassWrite` or `ClassExec` — as a required argument; there is no
way to define one without saying what it does. A single `Gate` decides what may
run, and `Registry.Call` is the only path to a handler, so nothing bypasses it.
A denied or failed call becomes a tool result the model can read and retry
against, not an aborted run.

**A message is a list of blocks, not a string.** One assistant turn can carry
text and a tool call together, and a reasoning model adds thinking that has to
go back untouched. A `Content string` field has nowhere to put any of it. Today
there are three kinds — text, tool use, tool result — and the rest arrive with
the features that emit them.

**Streaming only.** Every provider returns a channel; a non-streaming backend
returns a stream of one chunk. One code path, so there is no second one to drift.

**A run cannot end silently.** Exactly one of `RunFinished`, `RunError` or
`RunCancelled` is always the last event. A stream that ends with neither a
completion nor an error is a truncated answer, and truncated answers are
failures.

## Layout

```
agent/              the run loop and the event stream
model/              the provider seam: messages, blocks, chunks
tool/               typed tools, reflected schemas, the permission gate
provider/anthropic/ Claude, over Anthropic's official Go SDK
examples/           runnable: basic (no key needed), live, chat
docs/superpowers/   the design spec and the phase plans
```

Public packages sit at the repository root so an import reads
`ergon/agent`. Nothing imports `agent`; dependencies point one way.

## Scope

Deliberately narrow and deep: two or three implementations per extension point,
then enrich. agno has 56 model providers, 162 tool modules and 22 vector
databases, and it grows faster than a small project could follow — chasing that
breadth would produce a permanently incomplete clone. Being an MCP client,
rather than reimplementing every integration, is how the tool surface grows
without the maintenance.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). The non-negotiables are there, and they
are short.

## Licence

[Apache 2.0](LICENSE).
