# A Go-native agent framework and runtime — design

Status: draft for approval · Date: 2026-12-05 · Working name: `agnogo` (placeholder, owner to choose)

## 1. Intent and the why

Build an open-source, Go-native agent framework whose reference design is agno, and ship it
as both a **library** (an agno-shaped `Agent` object) and a **runtime** (a daemon serving
agents over HTTP/SSE, in the shape of agno's AgentOS).

This is a new project. It is not a migration of any existing Python service, and nothing in
it is scoped to or constrained by Mira or any other internal product.

### The motivation, corrected by measurement

The stated reason was "Python is slow; Go is fast, concurrent and clean." Measurement on the
development host says the speed half of that is wrong, and the rest is right and large.

Measured against agno 3.0.9 on CPython 3.12, and against the spike in this repo:

| | agno 3.0.9 (measured) | Go (measured) |
|---|---|---|
| Cold start, agent import | 0.39–0.66 s | 0.00 s |
| Cold start, litellm model import | 2.94–7.49 s | — |
| Resident memory, framework loaded | 43.6 MB | 6.6 MB |
| Ship artifact | 1.1 GB venv, PyInstaller self-unpack per start | 4.8 MB static binary |
| Tool schema from a type, uncached | 49.4 µs | 7.2 µs (`google/jsonschema-go`) |
| Tool schema, cached | — | 19 ns |
| Tool/agent construction | 0.22 ms | 42 ns |

The decisive row is tool-schema generation. Python's `inspect` + Pydantic costs 49.4 µs;
Go reflection via `invopop/jsonschema` costs 42 µs — **1.2×, not a reason to rewrite
anything.** `google/jsonschema-go` reaches 7.2 µs, which is a real 7×, but the absolute
numbers are microseconds either way.

They are microseconds against an LLM call of 1,000–5,000 ms. Agno's entire per-run framework
CPU cost is already noise. **A Go rewrite will not make an agent answer faster, and this
project must not be sold or benchmarked on that claim.**

What the rewrite does buy, and what justifies it:

1. **Cold start collapses from seconds to zero.** The litellm import alone is 2.94–7.49 s.
   Anything short-lived, scale-to-zero, serverless, or per-request pays that every time.
2. **Footprint drops 6.6×** (43.6 MB → 6.6 MB resident), which sets how many concurrent
   agents fit on one box.
3. **Distribution becomes trivial**: one 4.8 MB static binary against a 1.1 GB virtualenv.
   No interpreter, no glibc floor, no runtime self-extraction.
4. **Real parallelism.** Async generators handle waiting on a model well, but the GIL
   serialises CPU work. Goroutines use every core, and a goroutine-per-session runtime is
   the natural Go shape.

The honest one-line pitch: **an agent runtime you can ship as a binary and start instantly,
not a faster way to call an LLM.**

## 2. Goals

- An `Agent` object with batteries attached — model, tools, memory, session, storage — whose
  ergonomics a current agno user recognises.
- A first-class **runtime**: one binary exposing agents over HTTP with a streamed event
  protocol, sessions and persistence.
- Typed tools declared once in Go, with schemas derived from the argument type.
- Streaming as the only path: a non-streaming call is a stream of one.
- MCP as the primary tool-extension mechanism, so third-party tooling arrives without us
  porting it.
- Narrow but deep: 2–3 implementations per extension point at v0.1, each production-grade,
  with breadth added later. This applies to every dimension — providers, stores, toolkits,
  vector stores, agent adapters.
- Single static binary, CGO off, as a hard build constraint.

## 3. Non-goals

- Feature parity with agno. Measured on agno **3.3.0** (2026-12-06): ~565k lines across 1,236
  files, overwhelmingly integrations — 162 tool modules, 56 model providers, 22 vector DBs,
  19 DB backends. We are not porting that inventory and will not claim to.

  **Parity is a moving target, and that is the point.** Between 3.1.7 and 3.3.0 agno added
  ~69k lines, grew `BaseDb` from 236 methods to 251, and grew AgentOS from 62 routes to 98.
  A team of our size cannot close a gap that widens faster than we could code. This is the
  strongest single argument for the non-goal: we compete on shape and operational
  properties, never on inventory.
- Porting agno's `BaseDb`, which is 251 methods and 82 abstract methods implemented 19 times.
- A graph/DAG orchestration engine. That is Eino's territory (see Approaches).
- Native document parsing for RAG. Python's `unstructured`/`pypdf`/`tokenizers` have no Go
  equivalent and we will not write one.
- Python interoperability, embedding, or a bridge of any kind.
- Being a drop-in replacement for any existing Python deployment.

## 4. Anti-goals

Outcomes that would make this a failure even if it shipped and worked:

- **Marketed on speed.** The measurements above say per-request latency will not improve.
  Promising it guarantees disappointed users and a credibility loss we cannot recover.
- **A fourth also-ran library.** If it ends up as another way to call a model with tools, it
  loses to Eino and Google ADK Go on maturity and funding. The runtime is the reason to exist.
- **A wide, shallow integration surface.** 40 half-tested providers is worse than 3 solid ones
  and is unmaintainable by a small team.
- **An API that reads like transliterated Python.** Reflective magic and `map[string]any`
  everywhere would discard the one thing Go offers the user: compile-time safety.
- **Chasing agno's release cadence.** This is an independent project, not a downstream fork.

## 5. Constraints

- Go 1.27+. CGO disabled, always — this is what makes the single-binary claim true and rules
  out `mattn/go-sqlite3`, FAISS bindings and most native vector libraries.
- Open source from the first commit; public API stability matters earlier than it would
  internally.
- Small team. Maintenance cost is the binding constraint on surface area, not build effort.
- The ecosystem is occupied and moving: verified against the Go module proxy on 2026-12-05 —
  Google ADK Go `v1.10.0` (2026-11-19), trpc-agent-go `v1.13.0` (2026-12-03), Genkit Go
  `v1.14.0` (2026-10-19), Eino `v0.9.23` (2026-11-09, still pre-1.0), Microsoft's Go agent
  framework in public preview. LangChainGo is effectively stale at `v0.1.14`.
- No native RAG parsing means knowledge ingestion must either call out to a service or accept
  a thinner reader set.

## 6. Approaches considered

### Approach 1 — Agent-object, batteries-included (agno-shaped)

One `Agent` struct carrying model, tools, memory, session and store; `Run(ctx, input)` returns
a channel of typed events. Teams and workflows layer on top.

- **For:** familiar to agno users; the "one object, everything wired" ergonomic is agno's
  actual product; easy to learn.
- **Against:** agno's constructor takes dozens of optional parameters, which in Go becomes
  functional options — workable but wordier. Risks a god-object if boundaries are not enforced.

### Approach 2 — Graph-first (Eino-shaped)

Every step a typed, composable node; an agent is a preset graph.

- **For:** more powerful for branching flows; type-safe with generics; checkpoint/resume falls
  out naturally.
- **Against:** this is precisely what Eino already is, with ByteDance behind it and 13–14k
  stars. Rebuilding it means competing on their strongest axis with none of their resources.
- **Rejected.**

### Approach 3 — Runtime-first (AgentOS-shaped)

Lead with the daemon: agents exposed over HTTP/SSE with sessions, persistence and an event
protocol. The loop is an implementation detail.

- **For:** Eino, ADK Go and Genkit are all *libraries*. Nobody owns the batteries-included
  **runtime** shape in Go, and it is exactly where Go's single binary, instant start,
  goroutine-per-session and low footprint pay off. It is the defensible niche.
- **Against:** a runtime without a pleasant library API is hard to adopt incrementally, and
  an HTTP protocol is a compatibility commitment from day one.

### Decision: Approaches 1 and 3, together — chosen by the owner

Ship the agno-shaped library API *and* treat the runtime as first-class from the first commit.
Approach 1 alone is an also-ran (anti-goal). Approach 3 alone is hard to adopt. Together they
are the gap in the Go ecosystem: agno's ergonomics with Go's operational properties.
Approach 2 is dropped.

## 7. What the spike established

587 lines in `model/` and `tool/`, with tests. Throwaway, but it settles three questions.

1. **Tool schemas are solved, and the risk I flagged is dead.** `google/jsonschema-go`
   reflects a Go struct into provider-shaped JSON Schema — `type: object`, `properties`,
   `required`, `additionalProperties: false`, descriptions from `jsonschema` tags, and no
   `$ref`. Generics keep the handler typed end to end:
   `tool.New("probe", desc, ClassRead, func(ctx, probeArgs) (string, error))` decodes the
   model's arguments straight into the caller's struct. **101 lines does the job of agno's
   3,034-line `tools/function.py`.**
2. **The provider wire layer is small.** 238 lines covers Anthropic Messages over SSE,
   including `input_json_delta` tool-call accumulation and the `tool_result` round trip.
3. **Permissions want to be an interface.** A `Gate` consulted on every tool lookup, with
   tools carrying a class (`read`/`write`/`exec`), is a few dozen lines and compile-checked.
   A read-only gate correctly refuses a write-class tool.

**Decided as a result:** use `google/jsonschema-go`, not `invopop/jsonschema`. It is 6×
faster (7.2 µs vs 42 µs), allocates 43 times vs 284, and the official MCP Go SDK
(`github.com/modelcontextprotocol/go-sdk` v1.9.0) already depends on it — so our tool types
and our MCP tool types are the same types, and we carry one dependency instead of two.

**Known wrinkle to handle:** `google/jsonschema-go` emits `"type": ["null","array"]` for
slice fields. Strict provider modes reject union types, so the schema must be post-processed
to collapse nullable unions.

## 8. What is not yet proven

Deliberately unbuilt, and where the remaining risk sits:

- The run loop and the streamed event taxonomy (agno has 37 event types).
- Sessions, runs and persistence.
- The HTTP/SSE runtime (agno's AgentOS exposes 98 routes as of 3.3.0).
- Teams, workflows, reasoning, memory, compaction.
- Multi-provider normalisation — one provider exists, not litellm's breadth.
- Knowledge/RAG end to end.

## 9. The design

### 9.1 Shape

```
model/      Provider interface; streamed chunks; one impl per backend
tool/       Tool, typed constructor, reflected schema, Registry, Gate
agent/      Agent, functional options, run loop, event taxonomy
session/    Session and Run records; Store interface
store/      Store implementations
mcp/        MCP client, exposing remote tools as Tools
config/     the declarative agent file the binary reads
server/     HTTP + SSE runtime: the AgentOS-shaped daemon
cmd/        the binary
```

`model` and `tool` have no dependency on `agent`. `agent` does not import `server`. The
runtime is a consumer of the library, never the reverse — this is what keeps Approach 1
usable standalone.

### 9.2 Streaming and events

`Agent[T]` is generic in its output type, and `Run(ctx, input) <-chan Event[T]` returns a
channel — channels, not iterators. Channels fit a
goroutine-per-session runtime, select/cancel, and fan-out to SSE; range-over-func (which
ADK Go uses) does not compose with `select`.

Events are **one struct with a kind tag**, not 37 types. Agno's 37 Python event classes
become one `Event` with a `Kind` and kind-specific optional fields. v0.1 emits roughly a
dozen: run started/content/completed/error/cancelled, model request started/completed, tool
call started/completed/error. The remaining kinds are reserved in the enum so adding them is
not a breaking change.

Every event carries `RunID`, `SessionID`, `AgentID` and a monotonic sequence number, so the
SSE protocol is resumable later without a protocol break.

### 9.3 Storage

A **small** `Store` interface — on the order of ten methods covering sessions, runs and run
events — not agno's 82. v0.1 ships three implementations, per the narrow-but-deep rule:

- in-memory (tests, ephemeral)
- SQLite via `modernc.org/sqlite` (pure Go, CGO-free, the default) — verified to build and run
  under `CGO_ENABLED=0`, statically linked, 6.4 MB including SQLite
- Postgres via `jackc/pgx`

Schema migrations are versioned from v0.1.

**Builder call:** sessions and runs carry a `user_id` column from the **first** migration even
though authentication is deferred, and the `Gate` is resolved **per request**, not fixed at
`Registry` construction. Retrofitting an identity column and per-caller authorisation onto a
versioned schema and a public interface is the exact pain §5 says we cannot afford; carrying
a nullable column and an extra parameter from day one costs nearly nothing.

### 9.4 Providers

v0.1 ships three:

- Anthropic (built in the spike)
- OpenAI
- OpenAI-compatible, configurable base URL — which covers Ollama, vLLM, Groq, Together,
  OpenRouter and any LiteLLM proxy in one implementation

Deliberately **no** litellm equivalent. The OpenAI-compatible shim covers most of the field
for a fraction of the surface.

### 9.5 Messages are content blocks, not strings

**Builder call, and a correction to the spike.** `model.Message` carries a list of typed
content blocks (text, tool use, tool result, thinking, image), not a single `Content string`
as the spike has it.

This is forced, not preferred: Anthropic extended thinking and OpenAI reasoning models
**error** unless prior thinking blocks are round-tripped verbatim in the next request. A
single string cannot carry them. `Message`, the `Chunk` kinds and the stored session format
are the most depended-on types in the module, so this has to be right before the `agent`
package is written.

**Builder call on portability:** sessions store **provider-neutral** blocks and are not pinned
to the provider that started them. Conversion to a provider's wire format happens in the
provider, and any lossy conversion is documented per provider. Normalisation lives in the
provider layer, never in the store.

### 9.6 Memory and the context window

**Builder call, filling a gap the reviewer found: memory appeared in the goals but in neither
the v0.1 sequence nor the deferral list.**

v0.1: the `Store` holds the full message history; every model request is built from it. On
context-window overflow the agent drops the oldest non-system messages until the request
fits, emits an event saying so, and continues. It never silently truncates and never hard-errors.

Summarisation, compaction and semantic memory are **deferred**. The store keeps messages, not
summarised state, so adding compaction later does not change the schema's meaning.

### 9.7 Tools

Three built-in toolkits — filesystem (read/ls/glob/grep/write/edit), shell (exec), HTTP fetch
— each tool carrying a class, every call passing the `Gate`. Filesystem access is confined
through `os.Root` so containment is enforced at the syscall level, not by convention.

**The leverage: MCP via the official SDK.** Rather than porting agno's 162 tool modules, the
runtime acts as an MCP client and surfaces remote tools as ordinary `Tool` values. The
ecosystem arrives without us maintaining it. This is the single highest-value decision in the
document and is in v0.1, not deferred.

**Builder call on MCP security posture.** Remote tools arrive with no class, and this is the
security posture of the headline feature, so it is decided here rather than left open:

- Server-supplied `readOnlyHint`/`destructiveHint` annotations are **never trusted** for a
  permission decision. They may be shown to a human; they do not grant anything.
- Class is **configured per MCP server** by the operator. An unconfigured server's tools
  default to the most restrictive class, and the `Gate` denies them.
- `Gate.Allow` therefore takes the tool's **origin** (which server it came from), not just its
  name and class. This is a signature change to the spike's public interface and must land in
  step 2, before anything depends on it.

**Builder call on transports:** v0.1 supports **streamable-HTTP MCP only**. stdio is deferred,
because spawning and supervising child processes contradicts the single-static-binary
deployment story and would drag process sandboxing into v0.1.

### 9.8 The runtime

**Owner decision: our own minimal protocol**, not wire-compatible with agno's AgentOS and not
an existing stream standard. This is what keeps the route and event reductions in §9.2 and
here legitimate. The path is versioned (`/v1/`) from the first commit, since §5 says we cannot
afford a breaking change later. Consequence accepted: agno's existing control-plane UI and
clients will not work against our binary, and any UI is ours to write.

Routes: create/list/get/delete a session, start a run, attach to a run's event stream over
SSE, cancel a run, list agents, health. A handful, not 98. The resume/approve route is
reserved but unimplemented (§9.13).

**Builder call, resolving a contradiction the reviewer found in the draft.** A run is
**background-owned**: it does not die with the HTTP request that started it, and a client
disconnect does not cancel it. Cancellation is explicit, via the cancel route. Run events are
persisted as they are emitted, so a client can attach late or re-attach and replay from a
sequence number — which is what makes the resumability §9.2 reserves actually deliverable.

Consequences accepted: the `Store` must persist run events from v0.1 (it is in the first
migration), and orphaned runs need an expiry policy. v0.1 is explicitly **single-node**, and
**one active run per session**; concurrent runs on one session are rejected, which avoids
needing optimistic concurrency in the store.

### 9.9 Knowledge and RAG — deferred

Not in v0.1, in either interfaces or implementation. The draft contradicted itself here; this
is the resolution, and it matches the narrow-but-deep rule. Document parsing is a stated
non-goal regardless of when retrieval arrives.

### 9.10 External agent adapters — deferred

Agno's `agents/` package wraps external agent runtimes (claude, codex, antigravity, langgraph,
dspy). Two or three of these are worth having, but **after** v0.1. The draft contradicted
itself here too; this is the resolution.

### 9.11 Typed structured output

**Owner decision: in the v0.1 public API, as a generic `Agent[T]`.**

`Agent[T]` carries an output type; the terminal event carries a `Result T`. `Agent[string]`
is the unstructured case, so there is one type, not two. The output schema comes from the
same `google/jsonschema-go` reflection path as tool arguments, which means the
nullable-union collapse in §9.5 applies to output schemas too.

Provider plumbing differs and is hidden behind the provider seam: Anthropic via forced tool
use, OpenAI via `response_format` with strict schemas.

Because this fixes the signature of the most public type in the module, it lands before the
`agent` package is written, not after.

### 9.12 Configuration — the binary serves agents without Go

**Owner decision: both the library and a config-driven binary.**

The library is Approach 1: you construct an `Agent[T]` in Go. The shipped binary is Approach 3:
it reads a declarative file and serves agents with no Go written, which is what the
one-binary, instant-start pitch in §1 actually promises a user.

v0.1 config covers: named providers (with base URL and key source), named stores, agent
definitions (model, instructions, toolkits, MCP servers, output schema), and per-MCP-server
tool classes (§9.7). Secrets are referenced by environment variable, never inlined.
Validation is strict and startup fails loudly on an unknown key.

Hot reload is **out** of v0.1. This layer is new scope that the first draft did not account
for and it has its own step in §10.

### 9.13 Human-in-the-loop approval — designed for, not implemented

**Owner decision: make it possible in v0.1, ship it in v0.2.**

In v0.1 the run loop is written so it can **suspend** between a tool call being requested and
executed; the event enum reserves an awaiting-approval kind; the store's run record can hold
a paused run's in-flight state; and the route space reserves a resume endpoint. No approval
route, policy or UI ships.

This is close to free because runs are already background-owned with persisted events
(§9.8). What it buys is avoiding a retrofit that reserving an enum value alone would not cover.

## 10. Sequencing

1. Provider seam + Anthropic + fake provider. *(spike done, but see step 2)*
2. **Rework the spike's public types before anything depends on them.** Everything here is a
   signature change to code that already exists, so it comes before the run loop:
   port `SchemaOf` from `invopop/jsonschema` to `google/jsonschema-go` and drop the invopop
   dependency (recorded in §7 as decided, **not yet implemented** — the spike still reflects
   via invopop and `go.mod` requires both); collapse nullable-union types for strict
   providers; change `Message` to content blocks (§9.5); add the origin parameter to
   `Gate.Allow` (§9.7).
3. The `Agent[T]` type and its options, with typed output wired through the provider seam
   (§9.11). Settled here because it fixes the module's most public signature.
4. Event taxonomy and the run loop: the tool-call cycle, the overflow behaviour in §9.6, and
   the suspend seam in §9.13.
5. Session, run and run-event records; in-memory and SQLite stores; the first migration,
   including `user_id`, persisted events and the paused-run field.
6. The HTTP/SSE runtime at `/v1/`, with background-owned runs and attach/replay.
7. MCP client (streamable-HTTP), with per-server class configuration.
8. The config layer and the serving binary (§9.12).
9. OpenAI and OpenAI-compatible providers.
10. Postgres store.
11. Docs, examples, and the public API-stability statement.

Deferred past v0.1: knowledge/RAG, compaction and semantic memory, teams, workflows, external
agent adapters, stdio MCP, authentication, human-in-the-loop approval.

## 11. Left to the builder

- Package and module naming, and the project's public name.
- Exact functional-option names and the `Event` struct's field layout.
- SQL schema and migration mechanics; the orphaned-run expiry policy's defaults.
- SSE framing details (event names, retry, heartbeat cadence).
- Test strategy beyond the fake provider; whether to record real provider fixtures.
- Logging and tracing choices (`slog` assumed; OpenTelemetry deferred).
- CI, release and cross-compilation setup.
- Retry/backoff policy, max tool iterations, token budgets.
- Whether to offer a collect-to-result convenience over the event channel.
- Whether the runtime also *serves* MCP, in addition to consuming it.

## 12. Calls made during the builder review

Recorded so they can be checked rather than discovered later. Each is the builder's call, not
the owner's decision:

| Call | Where |
|---|---|
| `Message` carries content blocks; thinking blocks round-trip verbatim | §9.5 |
| Sessions are provider-neutral and not pinned to a provider | §9.5 |
| v0.1 memory = full history + oldest-first eviction on overflow, with an event | §9.6 |
| MCP server hints never grant permission; class configured per server; `Gate.Allow` takes an origin | §9.7 |
| MCP streamable-HTTP only in v0.1; stdio deferred | §9.7 |
| Runs are background-owned; events persisted; disconnect does not cancel | §9.8 |
| Single-node, one active run per session in v0.1 | §9.8 |
| `user_id` in the first migration; `Gate` resolved per request | §9.3 |
| Knowledge/RAG and agent adapters out of v0.1 (draft contradicted itself) | §9.9, §9.10 |
| Porting off `invopop/jsonschema` is real work in step 2, not already done | §10 |

## 13. Owner decisions

Taken 2026-12-05, after the builder review. Folded into §9 above.

| Question | Decision | Consequence |
|---|---|---|
| Protocol identity | **Our own minimal protocol**, versioned `/v1/` | §9.2 and §9.8 reductions stand; agno's UI/clients will not work against us; any UI is ours |
| How agents are declared | **Library *and* config-driven binary** | New `config/` package and a new sequencing step (§9.12); the one-binary pitch becomes true |
| Typed structured output | **In v0.1, as generic `Agent[T]`** | Fixes the module's most public signature; must land before the run loop (§9.11) |
| Human-in-the-loop approval | **Designed for in v0.1, shipped in v0.2** | Suspendable run loop, reserved event kind, store field and route; no approval flow ships (§9.13) |

### Still open, for sizing rather than design

Team size, any deadline, whether v0.1 is a compatibility promise or explicitly "v0.x,
breaking changes expected", and the public repo and licence. None of these change the design;
they change how much of §10 is reachable and how hard step 11's stability statement commits.
