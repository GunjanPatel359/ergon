# ergon

A Go-native agent framework and runtime. Build an agent as a library, or run one
as a single static binary.

> **Status: pre-release, `v0.x`.** The API will break without notice until
> `v0.1.0`. It is being built one layer at a time, each small enough to read in
> one sitting:
>
> 1. **Chat** — an agent, a provider, a conversation that remembers. *Done.*
> 2. **Tools** — typed tools, a permission gate, the model-tool loop. *Next.
>    A first version is kept at the `with-tools` tag.*
> 3. **Persistence** — conversations that survive a restart.
> 4. **Runtime** — the same agent served over HTTP.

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

The scripted provider replays replies you write, so a run is deterministic and
costs nothing:

```bash
make example        # or: go run ./examples/basic
```

```
you> hi there
  delta "Hello!"
  delta " I am "
  ...
  finished: Hello! I am a scripted model.
  (2 messages remembered)
```

## Try it against Claude

One question:

```bash
export ANTHROPIC_API_KEY=sk-ant-...
go run ./examples/live "why is the sky blue?"
```

Or a conversation that remembers what you said:

```bash
go run ./examples/chat
```

## Using it

```go
chat := agent.New(agent.Config{
    Provider: anthropic.New(),
    System:   "You are terse.",
}).NewSession()

for e := range chat.Send(ctx, "What is Go good at?") {
    switch e.Kind {
    case agent.TextDelta:
        fmt.Print(e.Text)
    case agent.RunFinished:
        fmt.Printf("\n(%d in / %d out tokens)\n", e.Usage.InputTokens, e.Usage.OutputTokens)
    case agent.RunError:
        log.Fatal(e.Err)
    }
}
```

`Send` again and the model sees the whole conversation. For a single question
with no memory, use `agent.Run`.

## Design

**Streaming only.** Every provider returns a channel; a non-streaming backend
returns a stream of one chunk. One code path, so there is no second one to drift.

**A run cannot end silently.** Exactly one of `RunFinished`, `RunError` or
`RunCancelled` is always the last event. A stream that ends with neither a
completion nor an error is a truncated answer, and truncated answers are
failures.

**A failed turn is forgotten.** A `Session` only keeps a turn that finished, so
a cancelled or broken answer never sits in the history being re-sent.

## Layout

```
agent/              the agent, one turn, the session, the events
model/              the provider seam: messages, requests, chunks
provider/anthropic/ Claude, over Anthropic's official Go SDK
examples/           runnable: basic (no key needed), live, chat
docs/               the architecture diagram, the design spec and plans
```

[docs/architecture.png](docs/architecture.png) shows every struct and how one
turn moves through them.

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
