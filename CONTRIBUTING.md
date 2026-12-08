# Contributing

## Getting set up

```bash
git clone https://github.com/GunjanPatel359/ergon
cd ergon
make all          # tidy, fmt, vet, test, race
```

Go 1.27 or newer. No other tooling is required to run the suite.

For the linter:

```bash
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
make lint
```

## The rules that are not negotiable

- **`CGO_ENABLED=0` must stay green.** What we ship is a single static binary,
  so no dependency may require cgo. The race detector is the one exception, and
  it runs as its own pass — `make race` — because it needs cgo itself.
- **Tests before implementation.** Write the failing test, watch it fail for the
  right reason, then write the least code that passes.
- **Concurrency tests get hammered.** A test that cancels a context and asserts
  on the result can pass by luck. `make flake` runs them 200 times; a real bug in
  the run loop was found exactly this way and would not have shown up otherwise.
- **Streaming only.** Every provider call returns a channel. A non-streaming
  backend returns a stream of one chunk. There is no second code path.
- **No `$ref` and no union `type` in a tool schema.** Strict provider modes
  reject both.
- **Nothing ships unused.** No type, field or method lands before the code that
  needs it. Speculative surface is the thing that makes a codebase unreadable,
  and a reader cannot tell it apart from the parts that matter.
- **Server-supplied annotations never grant permission.** A tool's `Class` is set
  by whoever defines it, never by the model and never by a remote server.
- **Few, short code comments.** Explain the reasoning in the commit message, the
  plan, or a `.trail` learning instead.

## Scope

Breadth is capped on purpose: two or three implementations per extension point,
then deepen. A fourth provider before the first three are solid works against
the plan. The design and its reasoning live in `docs/superpowers/`.
