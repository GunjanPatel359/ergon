---
title: We build our own agent protocol instead of staying wire-compatible with agno
author: Gunjan
date: 2026-12-06
branch: main
id: l-d8b52a1a
scope: repo
status: active
src: agent
touches:
  - docs/superpowers/specs/2026-12-05-go-native-agent-runtime-design.md
  - docs/superpowers/plans/2026-12-05-phase-roadmap.md
  - docs/superpowers/plans/2026-12-05-phase-1-library-core.md
  - go.mod
  - CONTRIBUTING.md
  - README.md
  - agent/run.go
  - agent/session.go
  - model/message.go
  - docs/architecture.png
---

## Decided
This is a new Go-native agent framework and runtime, with agno (Python) as a *reference design* only. We define our own types, our own event taxonomy and our own HTTP/SSE surface. We do not try to accept agno's request shapes or reproduce its responses.

The shape we are building is agno's two halves at once: an `Agent` library you embed, and a batteries-included runtime that serves agents over HTTP/SSE.
Reflect Go structs into JSON Schema with `github.com/google/jsonschema-go`.

Two reasons. It is ~6x faster cold (7.2 µs vs 42 µs per schema, 43 allocs vs 284). More importantly, the official MCP Go SDK already depends on it, so our tool types and MCP's tool types are the same types — no conversion layer between a local tool and a remote MCP tool.
Verification is two passes, not one:

- correctness and the shipping constraint, with cgo off
- the race detector, with cgo on

The project's hard rule is that the binary we ship is a single static CGO-free executable. That rule is about the build, not about the test harness, so enabling cgo purely to run `-race` on a developer machine or in CI breaks nothing.
The run loop is split in two: an inner function that drives the conversation and *returns* the run's terminal event, and a thin wrapper that sends it and closes the channel. The inner function never sends a terminal event itself.

Every exit path therefore produces exactly one of finished, errored or cancelled, and no path can end a run silently. Non-terminal sends still abandon on context cancellation, so cancelling is prompt; the terminal send does not, so it is always delivered.

The contract on the caller is to read until the channel closes. Cancelling the context stops the work but does not excuse draining.
Each Go package sits at the repository root, one per concept, so a user writes `import "github.com/GunjanPatel359/ergon/agent"`. Everything that is not Go code lives under `docs/`, which is what keeps the root from turning into a soup of code and support material.
Talk to Claude through Anthropic's official Go SDK, not hand-rolled HTTP and SSE.

The deciding evidence was the reference design: agno imports the official `anthropic` Python package, and leans on its private streaming internals, while keeping it out of the base install as an optional extra. A plain install of agno cannot reach any model at all — every provider is opt-in. That is the shape to copy, not the dependency-free purity we were about to invent.

The vendor owns the wire format, which is the part that actually rots. Within the last year `budget_tokens` became a 400, thinking display silently flipped its default, forced tool use was removed, and `refusal` appeared as a stop reason. The SDK also reassembles tool-call arguments from streaming fragments, which was the fiddliest piece we would have written ourselves.
The house style is few, short code comments, with the reasoning put in the commit message instead. Doc comments on exported identifiers are not covered by that rule. They are the library's public documentation: they are what `go doc` and pkg.go.dev show to someone deciding whether to use this, and they are the only explanation a consumer ever sees.

So the linter's rule requiring a comment on every exported symbol stays on, and every exported type, function, method, constant block and error variable carries one. One line each, saying something a reader could not get from the name.
Cut every exported thing with no caller before touching the structure again.
Readability complaints had been answered twice with a reshuffle (a `src/`
folder, then one-file-per-topic) and neither helped, because the volume of
speculative surface was the actual problem, not where it sat.

The rule now lives in CONTRIBUTING: nothing ships unused. Serialisation,
thinking blocks and image blocks come back when a test needs them.
ergon is rebuilt in layers, each small enough to review in one sitting: chat
(agent, provider, a session that remembers), then tools, then persistence, then
the HTTP runtime. The owner could not review the tools-and-loop version as a
whole, and code the owner cannot review does not get to stay.

With tools gone a Message is a role and a text, not a list of blocks, and a turn
is one model call, not a loop. Both come back with the tools layer.

## Tried and ruled out
- **Wire-compatibility with agno.** Rejected because parity is a moving target that widens faster than a small team can close it. Between agno 3.1.7 and 3.3.0 alone agno added ~69k lines; its database interface grew from 236 to 251 methods and its runtime from 62 to 98 routes. Chasing that means never shipping anything of our own.
- **A graph-first framework** (nodes, edges, compiled workflows). Rejected as direct competition with Eino, which is funded, mature and already owns that shape in Go. The gap in the Go ecosystem is the *runtime*: Eino, Google ADK Go, Genkit Go and trpc-agent-go are all libraries, and nobody owns the batteries-included runtime shape.
- **Porting agno's 162 tool modules.** Rejected in favour of being an MCP client and surfacing remote tools as ordinary tool values. This is the single biggest scope saver in the design.
`github.com/invopop/jsonschema` v0.14.0. The spike used it and it works fine, but it is slower, allocates far more, and would have forced a translation shim at the MCP boundary for no gain.
Running both in one command. It cannot work: Go refuses outright with `-race requires cgo; enable cgo by setting CGO_ENABLED=1`, because the race detector is implemented in C. The phase plan originally specified a single combined command in four places, so every task would have hit the same wall.

Dropping `-race` to keep one command was the other option, and it is the worse trade. The run loop is goroutine-per-session with channels everywhere, which is exactly the code where the race detector earns its keep.
Emitting the terminal event from inside the loop, with every send guarded by a `select` on the context's done channel. It looks right and passes a single test run, but it is wrong: when the context is already cancelled, the guarded send loses the select race and the function returns having emitted **nothing**. The consumer sees an empty closed channel and cannot tell a cancelled run from a crashed one.

A non-blocking terminal send (`select` with `default`) was the other candidate. Rejected: it silently drops the final event whenever a slow but honest consumer has let the buffer fill, which trades a rare bug for a common one.
A `src/` wrapper holding every package. It was tried, the move was made, and it was reverted, because import paths are the directory tree below `go.mod`: with the packages in `src/`, every import a user writes carries `ergon/src/agent`, which was not acceptable.

Moving `go.mod` into `src/` to get the prefix back does not work either, and makes things worse. A module in a subdirectory must declare that subdirectory in its own module path, and its release tags must be prefixed with it too — tagging `src/v0.1.0` rather than `v0.1.0` for the life of the project.

`internal/` solves a different problem and is wrong here. It is a compiler-enforced ban on outside imports, so putting the public API in it would stop anyone embedding the library. It is still the right home, later, for pieces we refuse to support: the SSE encoder, the config loader, the migration runner.
Hand-rolling the request and the event stream, to keep the module dependency-free. Rejected once the numbers and the precedent were both in: it buys a smaller dependency graph and costs us a permanent treadmill on someone else's format, plus fixtures that can only ever confirm our own understanding of it.

Putting the provider in its own module right away, so its dependencies stay opt-in, was deferred rather than rejected. It is worth knowing that this is reversible at no cost to users: the import path is identical whether the directory is part of the root module or its own, so splitting it later changes how it is fetched and nothing in anyone's code.
A stream that fails after it has started used to be reported as success with a truncated answer. The run loop now requires a stream to end with either a done or an error chunk, and treats anything else as a failure.

In the code: `provider/anthropic/anthropic.go`, with the decision and the measured costs written up under Task 2 of `docs/superpowers/plans/2026-12-05-phase-1-library-core.md`.
Turning the rule off, on the grounds that the house style forbids comments. Rejected: it conflates two different things. The style rule exists to stop code being narrated line by line, not to leave the public surface undocumented.

Writing the comments as restatements of the identifier, purely to satisfy the linter, is the other failure and is worse than having none. A comment that only repeats the name is noise that a reader has to filter.
A `src/` directory: rejected outright, because Go derives import paths from the
directory tree, so it would have put `src/` in the middle of every import.

## Watch out
Breadth is deliberately capped: 2-3 implementations per extension point (providers, stores, toolkits), then enrich. A PR that adds a fourth provider before the first three are solid is working against the plan.

"Go is faster than Python" is **not** the pitch, and the spec names it as an anti-goal. Measured: framework CPU is microseconds against LLM calls of 1,000-5,000 ms, so Go will not make an agent answer faster. The real wins are cold start (agno's litellm import alone is 2.9-7.5 s, ours is zero), memory (6.6 MB vs 43.6 MB RSS), true parallelism without a GIL, and distribution (a 1.1 GB venv becomes a 4.8 MB static binary).

In the code: the design lives in `docs/superpowers/specs/2026-12-05-go-native-agent-runtime-design.md` (section 4 holds the anti-goals, section 3 the "parity is a moving target" argument). Phasing is in `docs/superpowers/plans/2026-12-05-phase-roadmap.md`.
`google/jsonschema-go` emits `"type": ["null", "array"]` for a Go slice. Strict provider modes reject a union `type`, and they reject `$ref` too. Collapse nullable unions to the single concrete type before any schema reaches a provider, and keep schemas flat.

The shape a provider will accept: `additionalProperties: false`, `required` listing the non-pointer fields, enums and minimum/maximum carried through, no `$ref`.

In the code: the constraint is written into `docs/superpowers/plans/2026-12-05-phase-1-library-core.md` under Global Constraints, and Task 3 of that plan owns the reflection code. A probe test proving the required schema shape is at `~/Desktop/agno-go-poc/tool/schema_probe_test.go` in the throwaway spike.
The race pass is noticeably slower — the cancellation test alone takes about a second under `-race` versus milliseconds without — because it is paced by a deliberate per-chunk delay. That is expected, not a hang.

Do not let the cgo-enabled test pass drift into the release path. Nothing we ship is ever built with cgo on.

In the code: the two commands are written into `docs/superpowers/plans/2026-12-05-phase-1-library-core.md`, in Global Constraints and in each task's verification step. The cancellation test that the delay slows down is `TestFakeStopsOnCancelledContext` in `model/fake_test.go`.
A single test run does not catch this class of bug, because it depends on which arm of a `select` wins. It only showed up under `go test -count=200`. Any test that cancels a context and then asserts on events needs to be hammered, not run once.

In the code: the split is `run` and `loop` in `agent/agent.go`; the test that catches it is `TestRunStopsWhenTheContextIsCancelled` in `agent/agent_test.go`.
`src/` and tidy import paths are mutually exclusive. If the root ever feels crowded again, the fix is to nest packages under their parent concept — providers under `model/`, stores under `store/` — not to add a wrapper above them.

In the code: the rule is recorded in the Global Constraints of `docs/superpowers/plans/2026-12-05-phase-1-library-core.md`.
Weight is real but it is pay-per-use. A binary that imports the provider is 11 MB against 3.2 MB for one that does not, because the linker prunes what is unimported — so only code that actually calls Claude pays for it. The dependency graph, though, is inherited by everyone: 17 indirect entries, including an OpenTelemetry tree we never touch, and `invopop/jsonschema`, the reflector we deliberately rejected, which now rides in anyway.

The same reasoning applies to the next provider. Take the vendor's SDK, and keep each one behind the `model.Provider` seam so no vendor's types leak past it.
The distinction is position, not wording: a comment attached to an exported identifier is documentation and belongs; a comment inside a function body explaining how the code works almost always belongs in the commit message instead.

In the code: the rule is configured in `.golangci.yml` under the revive settings, and the standard is written down in `CONTRIBUTING.md`.
Measured against real Go libraries in the local module cache, by package count
rather than opinion:

- spf13/cobra: 6,121 lines, ONE package, 14 root files, command.go alone ~2,000 lines
- charmbracelet/bubbletea: 4,843 lines, ONE package, 23 root files
- charmbracelet/lipgloss: 3,773 lines, one root package + 3 small subpackages
- none of the three use internal/
- ergon at the time: 1,113 lines in FOUR packages

A quarter of bubbletea's code and four times the packages. Reading one request
meant hopping model -> tool -> agent -> provider/anthropic and holding four
import prefixes in mind for a very small amount of code. Big files in one flat
package are the Go norm for a library; many small packages are not.

Collapsing model, tool and agent into a single root `ergon` package (keeping
provider/anthropic as the only subpackage) is proposed and NOT yet decided.
Do not re-measure this from memory; the numbers above came from
$(go env GOMODCACHE).

In the code: see CONTRIBUTING.md for the unused-surface rule, and the layout
section of README.md for the current package list.
The first tools implementation is kept at the git tag `with-tools`. Read it
before rebuilding the tools layer; bring it back in pieces the owner reviews,
never wholesale.

In the code: `agent/run.go` (`Agent.turn`), `agent/session.go`,
`model/message.go`, `README.md` status section, `docs/architecture.png`.
