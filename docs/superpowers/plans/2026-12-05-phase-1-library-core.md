# Phase 1 — Library Core Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Go library in which you construct an `Agent[T]`, give it tools, run it against a real provider, get a typed result, and find the session and its runs persisted in SQLite.

**Architecture:** `model` is the provider seam (streamed chunks, content-block messages). `tool` turns typed Go functions into model-callable tools with reflected schemas, behind a permission `Gate`. `agent` owns `Agent[T]` and the run loop, emitting a channel of typed events. `session` defines the records and the `Store` interface; `store` implements it in memory and in SQLite. Dependencies point one way: `agent` → `tool`, `model`, `session`; nothing imports `agent`.

**Tech Stack:** Go 1.27+, CGO disabled. `github.com/google/jsonschema-go` (schema reflection), `modernc.org/sqlite` (pure-Go SQLite), stdlib for everything else.

**Spec:** [`../specs/2026-12-05-go-native-agent-runtime-design.md`](../specs/2026-12-05-go-native-agent-runtime-design.md)

**Starting point:** a **fresh, empty repository**. The spike at `~/Desktop/agno-go-poc` (`model/`, `tool/`) is reference material to read, not a base to inherit — nothing is carried over. Task 1 creates the repo.

## Global Constraints

- Go 1.27 or newer. `CGO_ENABLED=0` must build and test green — no `mattn/go-sqlite3`, no native vector libraries.
- The race detector needs cgo, so `-race` runs are a separate `CGO_ENABLED=1` pass. The CGO-free rule is about what we ship, not about how we test.
- Phase 1's only direct dependencies are `github.com/google/jsonschema-go` and `modernc.org/sqlite`. Anything else needs a reason.
- Streaming only: every provider call returns a channel; a non-streaming call is a stream of one chunk.
- No tool schema may contain `$ref` or a union `type` — provider strict modes reject both.
- `model` and `tool` must not import `agent`. `agent` must not import `server` or `config`.
- Thinking-block content round-trips to the provider **verbatim**, signature included.
- Server-supplied MCP annotations never grant permission.
- Keep code comments few and short; explain in the commit message or the docs instead.
- Go packages sit at the repository root, one per concept, so an import reads `ergon/agent`. A wrapper directory such as `src/` cannot be added without appearing in every import path, because import paths follow the directory tree from `go.mod`. Non-code material lives under `docs/`.

## Review Focus

Five input classes the spec implies but never names. Each has a test in the task that owns the code.

1. **A tool handler panics.** Expected: the run survives, emits `ToolCallError`, and the process does not die. (Task 6)
2. **The model calls a tool that does not exist or the `Gate` denies.** Expected: an error tool-result goes back to the model so it can recover — not an aborted run. (Task 6)
3. **The model emits malformed JSON tool arguments.** Expected: a tool error the model can retry against, not a crash or a silent empty-struct call. (Task 3 for decode, Task 6 for loop behaviour)
4. **The context is cancelled mid-stream.** Expected: `RunCancelled` is emitted, the run is marked cancelled in the store, and no goroutine leaks. (Task 6)
5. **The context window cannot fit even the system prompt plus the latest user message.** Expected: a clear error, not an infinite eviction loop. (Task 6)

---

### Task 1: The repository and the provider seam

**Files:**
- Create: `go.mod`, `.gitignore`, `model/model.go`, `model/message.go`, `model/fake.go`
- Test: `model/message_test.go`, `model/fake_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: `model.Role` (`RoleSystem`, `RoleUser`, `RoleAssistant`, `RoleTool`); `model.BlockKind` (`BlockText`, `BlockThinking`, `BlockToolUse`, `BlockToolResult`, `BlockImage`); `model.Block`; `model.Message{Role Role; Blocks []Block}`; helpers `model.UserText(string) Message`, `model.AssistantText(string) Message`, `model.ToolResult(callID, content string, isErr bool) Message`, method `(Message).Text() string`; `model.ToolCall{ID, Name string; Args json.RawMessage}`; `model.ToolDef{Name, Description string; Parameters map[string]any}`; `model.Request{Model, System string; Messages []Message; Tools []ToolDef; MaxTokens int; Temperature float64}`; `model.Usage{InputTokens, OutputTokens int}`; `model.ChunkKind` (`ChunkText`, `ChunkToolCall`, `ChunkDone`); `model.Chunk{Kind ChunkKind; Text string; ToolCall *ToolCall; Usage Usage; Stop string}`; `model.Provider` interface with `ID() string` and `Stream(ctx, Request) (<-chan Chunk, error)`; `model.Fake{Turns []Turn; ChunkSize int; Delay func()}` with `model.Turn{Text string; ToolCalls []ToolCall}`, `(*Fake).Reset()`, and `model.Call(id, name string, args any) ToolCall`.

- [ ] **Step 1: Create the repository**

```bash
mkdir -p <project-path> && cd <project-path>
git init
go mod init <module-path>
printf '*.db\n*.db-*\n/dist/\n' > .gitignore
git add . && git commit -m "chore: initial commit"
```

Copy `docs/superpowers/specs/` and `docs/superpowers/plans/` from the spike repo into the new one — the plan argues from the spec, so they travel together.

- [ ] **Step 2: Write the failing tests**

```go
func TestTextConcatenatesOnlyTextBlocks(t *testing.T) {
	m := Message{Role: RoleAssistant, Blocks: []Block{
		{Kind: BlockThinking, Text: "hmm", Signature: "sig-1"},
		{Kind: BlockText, Text: "Hello "},
		{Kind: BlockText, Text: "world"},
	}}
	if got := m.Text(); got != "Hello world" {
		t.Fatalf("Text() = %q, want %q", got, "Hello world")
	}
}

func TestThinkingSignatureSurvivesRoundTrip(t *testing.T) {
	in := Message{Role: RoleAssistant, Blocks: []Block{{Kind: BlockThinking, Text: "step one", Signature: "abc123"}}}
	b, err := json.Marshal(in)
	if err != nil { t.Fatal(err) }
	var out Message
	if err := json.Unmarshal(b, &out); err != nil { t.Fatal(err) }
	if out.Blocks[0].Signature != "abc123" || out.Blocks[0].Text != "step one" {
		t.Fatalf("round trip lost thinking block: %+v", out.Blocks[0])
	}
}

func TestBlockKindMarshalsAsName(t *testing.T) {
	b, _ := json.Marshal(Block{Kind: BlockToolUse})
	if !bytes.Contains(b, []byte(`"tool_use"`)) {
		t.Fatalf("BlockKind marshalled as a number, not a name: %s", b)
	}
}

func TestToolResultHelper(t *testing.T) {
	m := ToolResult("call-9", "boom", true)
	if m.Role != RoleTool || m.Blocks[0].ID != "call-9" || !m.Blocks[0].IsError {
		t.Fatalf("got %+v", m)
	}
}

func TestFakeStreamsScriptedTurnsInOrder(t *testing.T) {
	f := &Fake{Turns: []Turn{{Text: "hi", ToolCalls: []ToolCall{Call("c1", "probe", map[string]any{"host": "x"})}}, {Text: "done"}}}
	// turn 1: ChunkText... then ChunkToolCall then ChunkDone{Stop:"tool_use"}
	// turn 2: ChunkText... then ChunkDone{Stop:"end_turn"}
}

func TestFakeStopsOnCancelledContext(t *testing.T) {
	// cancel before draining; the channel must close and the goroutine must not block
}
```

- [ ] **Step 3: Run tests to verify they fail**

Run: `go test ./model/ -v`
Expected: FAIL — package has no Go files.

- [ ] **Step 4: Implement the types in `model/model.go` and `model/message.go`**

`Block` carries, with `json` tags and `omitempty` on every optional field: `Kind BlockKind`, `Text string`, `Signature string` (thinking only — the provider's opaque signature, round-tripped verbatim), `ID string` (the tool-call id for `BlockToolUse`, the id being answered for `BlockToolResult`), `Name string`, `Args json.RawMessage`, `Content string`, `IsError bool`, `MediaType string`, `Data []byte`. `BlockKind` and `ChunkKind` implement `MarshalJSON`/`UnmarshalJSON` as snake_case names so stored sessions stay readable across versions.

- [ ] **Step 5: Implement `model/fake.go`**

One goroutine per `Stream`, a buffered channel, closed on every exit path, and every send in a `select` against `ctx.Done()`. Turn index advances per `Stream` call via `atomic.Int64`; past the end of the script the last turn repeats.

- [ ] **Step 6: Run tests to verify they pass**

Run: `CGO_ENABLED=0 go test ./model/ -v` then `CGO_ENABLED=1 go test ./model/ -race`
Expected: PASS both times, no race.

- [ ] **Step 7: Commit**

```bash
git add model/ go.mod
git commit -m "feat(model): provider seam, content-block messages, scripted fake"
```

---

### Task 2: The Anthropic provider — DONE

**Decision changed during implementation:** this uses Anthropic's official Go SDK rather than hand-rolled HTTP and SSE. The reference design does the same — agno imports the official `anthropic` Python package (and reaches into its private streaming internals), while keeping it out of the base install as the optional extra `agno[anthropic]`. Go has no extras; the equivalent, if the weight ever becomes a problem, is to move `provider/anthropic` into its own module, which changes how it is fetched but not a single import path.

What that bought: `Message.Accumulate` reassembles tool-call arguments from `input_json_delta` fragments, and Anthropic owns every future wire change — adaptive thinking, refusal stop reasons, fallbacks, eager input streaming.

What it cost, measured: a binary that imports the provider is 11 MB against 3.2 MB for one that does not, and 17 indirect dependencies land in `go.mod`. Go's linker prunes the unused ones, so only code that actually imports the provider pays the size. One irony worth knowing: the SDK depends on `invopop/jsonschema`, the reflector we rejected, so both are now in the graph.

**Files:**
- Created: `provider/anthropic/anthropic.go`
- Test: `provider/anthropic/anthropic_test.go` (10 tests, no API key needed — every one runs against an `httptest` server serving canned SSE)

**Produces:** `anthropic.New(opts ...option.RequestOption) *anthropic.Client` satisfying `model.Provider`; `anthropic.DefaultModel` (`claude-opus-5`); `anthropic.DefaultMaxTokens` (64000).

**Two model-package changes this task forced:**
- `model.ChunkError` with a `Chunk.Err` field. A stream can fail after it has started, and without this the agent reported a truncated answer as success.
- The run loop now treats a stream that ends with neither `ChunkDone` nor `ChunkError` as a failure, because a truncated body is not an answer.

**Design notes:**
- `Stream` pulls the first SSE event synchronously, so a 401 or 429 is returned as an error rather than becoming a channel that closes with nothing in it.
- A tool call is emitted at `content_block_stop`, never at `content_block_start` — before the block closes its arguments are incomplete.
- A thinking block's signature is passed back verbatim; reasoning models reject the turn otherwise.
- A `RoleTool` message becomes a `user` turn carrying `tool_result` blocks, which is how the wire represents it.
- `additionalProperties` and `required` survive the trip into the SDK's `ToolInputSchemaParam` via `ExtraFields`.
- An image block returns an error rather than being silently dropped.

**Verification run:** `CGO_ENABLED=0 go test ./... ` and `CGO_ENABLED=1 go test ./... -race`, both green; `vet`, `gofmt`, `go mod tidy` clean. Mutation-checked: dropping the signature, emitting tool calls at block start, and dropping `additionalProperties` each break exactly the test that should catch them.

**Not done here:** live verification against the real API, which needs a key in `ANTHROPIC_API_KEY`. Image blocks. Thinking configuration (`adaptive`, `display`, effort) — the request builder sends none, so the model's defaults apply.

---

### Task 3: Tools, reflected schemas, and the gate

**Files:**
- Create: `tool/tool.go`, `tool/schema.go`, `tool/registry.go`
- Test: `tool/schema_test.go`, `tool/registry_test.go`

**Interfaces:**
- Consumes: Task 1's `model.ToolDef`.
- Produces: `tool.Class` (`ClassRead`, `ClassWrite`, `ClassExec`); `tool.Origin{Kind, Server string}`, `tool.OriginBuiltin`, `tool.MCPOrigin(server string) Origin`; `tool.Handler func(ctx, json.RawMessage) (string, error)`; `tool.Tool{Name, Description string; Class Class; Origin Origin; Parameters map[string]any; Handler Handler}` with `(Tool).Def() model.ToolDef`; `tool.New[A any](name, desc string, class Class, fn func(context.Context, A) (string, error)) Tool`; `tool.NewMCPTool(o Origin, name, desc string, class Class, params map[string]any, h Handler) Tool`; `tool.SchemaOf[A any]() map[string]any`; `tool.Gate` interface `Allow(o Origin, name string, c Class) error`; `tool.ClassPolicy{Builtin Class; PerServer map[string]Class}`; `tool.Registry` with `NewRegistry(g Gate, tools ...Tool) *Registry`, `Defs() []model.ToolDef`, `Lookup(name string) (Tool, error)`, `Len() int`.

- [ ] **Step 1: Write the failing schema tests**

```go
type schemaArgs struct {
	Host string   `json:"host" jsonschema:"Hostname to probe"`
	Port int      `json:"port,omitempty" jsonschema:"TCP port"`
	Tags []string `json:"tags,omitempty" jsonschema:"Labels to attach"`
}

func TestSliceIsArrayNotNullableUnion(t *testing.T) {
	tags := SchemaOf[schemaArgs]()["properties"].(map[string]any)["tags"].(map[string]any)
	if tags["type"] != "array" {
		t.Fatalf("tags.type = %#v, want \"array\"", tags["type"])
	}
}

func TestSchemaHasNoRefAndIsObject(t *testing.T) {
	b, _ := json.Marshal(SchemaOf[schemaArgs]())
	if bytes.Contains(b, []byte("$ref")) { t.Fatalf("schema contains $ref: %s", b) }
	if SchemaOf[schemaArgs]()["type"] != "object" { t.Fatal("top-level type is not object") }
}

func TestRequiredFromNonOmitemptyFields(t *testing.T) {
	req := SchemaOf[schemaArgs]()["required"].([]any)
	if len(req) != 1 || req[0] != "host" { t.Fatalf("required = %#v, want [host]", req) }
}

func TestNestedStructUnionsAlsoCollapsed(t *testing.T) {
	type inner struct{ Names []string `json:"names,omitempty"` }
	type outer struct{ In inner `json:"in"` }
	b, _ := json.Marshal(SchemaOf[outer]())
	if bytes.Contains(b, []byte(`"null"`)) { t.Fatalf("nested union survived: %s", b) }
}

func TestHandlerRejectsMalformedJSON(t *testing.T) {   // Review Focus 3
	tl := New("probe", "d", ClassRead, func(ctx context.Context, a schemaArgs) (string, error) {
		t.Fatal("handler ran on malformed input"); return "", nil
	})
	if _, err := tl.Handler(context.Background(), json.RawMessage(`{"host":`)); err == nil {
		t.Fatal("want an error for truncated JSON, got nil")
	}
}

func TestEmptyArgsDecodeToZeroStruct(t *testing.T) {
	// a nil or empty RawMessage must call the handler with the zero value, not error
}
```

- [ ] **Step 2: Write the failing gate tests**

```go
func TestUnconfiguredMCPServerIsDenied(t *testing.T) {
	remote := NewMCPTool(MCPOrigin("weather"), "forecast", "d", ClassRead,
		map[string]any{"type": "object"}, func(ctx context.Context, _ json.RawMessage) (string, error) { return "sunny", nil })
	if _, err := NewRegistry(&ClassPolicy{Builtin: ClassExec}, remote).Lookup("forecast"); err == nil {
		t.Fatal("tool from an unconfigured MCP server was allowed")
	}
}

func TestConfiguredMCPServerAllowedUpToItsClass(t *testing.T)
//   PerServer{"weather": ClassRead} allows a read tool and denies a write tool from it

func TestBuiltinToolCarriesBuiltinOrigin(t *testing.T)
//   tool.New sets Origin == OriginBuiltin

func TestLookupOfUnknownToolErrors(t *testing.T)

func TestDefsAreSortedByName(t *testing.T)
//   stable tool order keeps provider prompt caching effective
```

- [ ] **Step 3: Run tests to verify they fail**

Run: `go test ./tool/ -v`
Expected: FAIL — package has no Go files.

- [ ] **Step 4: Implement `SchemaOf` in `tool/schema.go`**

Reflect with `jsonschema.For[A](nil)`, marshal to `map[string]any`, then walk the map collapsing every `"type"` that is a list into its single non-`"null"` element, recursing through `properties`, `items`, `$defs`, `oneOf`, `anyOf` and `allOf`. Strip `$schema` and `$id`. Cache by `reflect.Type` behind an `RWMutex`. Panic on a type that cannot be reflected — a bad tool type is a programming error, not a runtime condition.

- [ ] **Step 5: Implement `Tool`, `New`, `NewMCPTool` in `tool/tool.go`**

`New` sets `Origin: OriginBuiltin` and wraps `fn` in a handler that unmarshals into `A`, wrapping a decode failure with the tool's name.

- [ ] **Step 6: Implement `Registry` and `ClassPolicy` in `tool/registry.go`**

`ClassPolicy.Allow` permits a tool when its class is no more privileged than the ceiling for its origin, ordering `read < write < exec`. An MCP server absent from `PerServer` has **no** ceiling and is denied, so a missing map entry can never widen access. `Registry.Lookup` passes `t.Origin` to the gate.

- [ ] **Step 7: Run tests to verify they pass**

Run: `CGO_ENABLED=0 go test ./tool/ -v`
Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git add tool/
git commit -m "feat(tool): typed tools, reflected schemas, per-origin gate"
```

---

### Task 4: The event taxonomy

**Files:**
- Create: `agent/event.go`
- Test: `agent/event_test.go`

**Interfaces:**
- Consumes: `model.Usage`.
- Produces: `agent.Kind` with constants `RunStarted`, `RunContent`, `RunCompleted`, `RunError`, `RunCancelled`, `ModelRequestStarted`, `ModelRequestCompleted`, `ToolCallStarted`, `ToolCallCompleted`, `ToolCallError`, `HistoryEvicted`, `RunAwaitingApproval`; `(Kind).String() string`; `agent.ToolEvent{ID, Name string; Args json.RawMessage; Result string; Err string}`; `agent.Event[T any]{Kind Kind; Seq int64; RunID, SessionID, AgentID string; Text string; Tool *ToolEvent; Result T; Usage model.Usage; Err error}`.

- [ ] **Step 1: Write the failing tests**

```go
func TestKindStringsAreStableWireNames(t *testing.T) {
	want := map[Kind]string{
		RunStarted: "RunStarted", RunContent: "RunContent", RunCompleted: "RunCompleted",
		RunError: "RunError", RunCancelled: "RunCancelled",
		ModelRequestStarted: "ModelRequestStarted", ModelRequestCompleted: "ModelRequestCompleted",
		ToolCallStarted: "ToolCallStarted", ToolCallCompleted: "ToolCallCompleted",
		ToolCallError: "ToolCallError", HistoryEvicted: "HistoryEvicted",
		RunAwaitingApproval: "RunAwaitingApproval",
	}
	for k, s := range want {
		if k.String() != s {
			t.Errorf("Kind(%d).String() = %q, want %q", k, k.String(), s)
		}
	}
}

func TestUnknownKindStringIsNotEmpty(t *testing.T) {
	if Kind(200).String() == "" {
		t.Fatal("unknown kind stringified to empty, which would produce a nameless SSE event")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./agent/ -run TestKind -v`
Expected: FAIL — package `agent` has no Go files.

- [ ] **Step 3: Implement `Kind`, `String()` and `Event[T]` in `agent/event.go`**

`RunAwaitingApproval` is declared and named but never emitted in Phase 1 — it reserves the wire name so v0.2's approval flow is not a breaking change (spec §9.13). Order the constants so new kinds append at the end.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./agent/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add agent/event.go agent/event_test.go
git commit -m "feat(agent): one event struct with a kind tag"
```

---

### Task 5: Session records and the Store interface, in memory

**Files:**
- Create: `session/session.go`, `session/store.go`, `store/memory.go`
- Test: `store/storetest/suite.go` (a shared conformance suite), `store/memory_test.go`

**Interfaces:**
- Consumes: `model.Message`.
- Produces: `session.Session{ID, UserID, AgentID, Title string; Created, Updated time.Time}`; `session.Status` with `StatusRunning`, `StatusCompleted`, `StatusError`, `StatusCancelled`, `StatusAwaitingApproval`; `session.Run{ID, SessionID, UserID, AgentID string; Status Status; Created, Updated time.Time; Paused json.RawMessage}`; `session.StoredEvent{Seq int64; Payload []byte}`; `session.Store` interface with `CreateSession`, `GetSession`, `ListSessions`, `DeleteSession`, `AppendMessages`, `Messages`, `CreateRun`, `UpdateRun`, `GetRun`, `AppendEvent`, `Events`; `session.ErrNotFound`; `storetest.Run(t *testing.T, newStore func() session.Store)`.

- [ ] **Step 1: Write the conformance suite as the failing test**

`storetest.Run` is one exported function that every store implementation is pointed at, so SQLite in Task 7 inherits these assertions for free. It must assert:

```go
// in storetest.Run, each as a t.Run subtest:
//   "GetMissingSessionIsErrNotFound"       errors.Is(err, session.ErrNotFound)
//   "MessagesRoundTripBlocks"              a thinking block with a signature survives store+load
//   "MessagesPreserveOrder"                three appends come back in append order
//   "EventsFromSeqIsInclusiveAndOrdered"   Events(ctx, runID, 2) returns seq 2,3 not 1
//   "DeleteSessionRemovesItsMessages"      Messages after DeleteSession is empty, not an error
//   "ListSessionsFiltersByUserAndPages"    two users, limit 1, offset 1
//   "UpdateRunPersistsStatusAndPaused"     round-trip StatusAwaitingApproval with a Paused payload
```

- [ ] **Step 2: Run the suite against the memory store to verify it fails**

Run: `go test ./store/ -v`
Expected: FAIL — `store` has no Go files.

- [ ] **Step 3: Define the records and `Store` in `session/`**

`Paused json.RawMessage` is nullable and unused in Phase 1; it exists so v0.2's suspend has a column (spec §9.13). `UserID` is likewise carried everywhere and never enforced — the spec's §9.3 call is to pay for the column now, not the auth.

- [ ] **Step 4: Implement `store.NewMemory() session.Store`**

Guard every map with a single `sync.RWMutex`. `Messages` returns a copy, never the backing slice — a caller mutating returned history would corrupt the session silently.

- [ ] **Step 5: Run the suite to verify it passes**

Run: `CGO_ENABLED=0 go test ./store/ ./session/ -v`
Expected: PASS, all subtests.

- [ ] **Step 6: Commit**

```bash
git add session/ store/
git commit -m "feat(session): records, store interface and an in-memory store"
```

---

### Task 6: Agent[T], the run loop, and the event stream

**Files:**
- Create: `agent/agent.go` (type and options), `agent/run.go` (the loop), `agent/history.go` (request building and eviction)
- Test: `agent/run_test.go`

**Interfaces:**
- Consumes: Task 1 `model.Message`/`Block`, Task 3 `tool.SchemaOf` and `tool.Registry`, Task 4 `Event[T]`/`Kind`, Task 5 `session.Store`.
- Produces: `agent.New[T any](opts ...Option[T]) (*Agent[T], error)`; `(*Agent[T]).Run(ctx context.Context, sessionID, input string) <-chan Event[T]`; options `WithID`, `WithModel`, `WithModelName`, `WithInstructions`, `WithTools`, `WithStore`, `WithMaxIterations`, `WithContextWindow`, each `func(*Agent[T])` returned by `Option[T]`; `agent.ErrContextTooSmall`.

- [ ] **Step 1: Write the failing tests, driven by `model.Fake`**

```go
func TestTextOnlyRunEmitsStartContentCompleted(t *testing.T)
//   kinds in order: RunStarted, RunContent…, RunCompleted; Seq strictly increasing from 1

func TestToolCycleFeedsResultBackAndFinishes(t *testing.T)
//   Fake turn 1 returns a tool call, turn 2 returns text.
//   Expect ToolCallStarted, ToolCallCompleted, a second ModelRequestStarted, then RunCompleted.
//   The stored session must end with: user, assistant(tool_use), tool(tool_result), assistant(text)

func TestTypedOutputLandsOnRunCompleted(t *testing.T)
//   Agent[probeResult] with Fake returning the output tool call; Result is the decoded struct

func TestStringAgentSendsNoOutputSchema(t *testing.T)
//   Agent[string] must not add an output tool to the request's Tools

func TestPanickingToolBecomesToolCallError(t *testing.T)   // Review Focus 1
//   the run still reaches RunCompleted; no panic escapes

func TestUnknownOrDeniedToolFeedsErrorResultBack(t *testing.T)   // Review Focus 2
//   ToolCallError is emitted AND a tool-result block with IsError lands in history,
//   and the loop continues to the next model request

func TestMalformedToolArgsFeedErrorResultBack(t *testing.T)   // Review Focus 3

func TestCancelMidStreamEmitsRunCancelledAndPersists(t *testing.T)   // Review Focus 4
//   cancel during Fake's text chunks; last event is RunCancelled;
//   GetRun reports StatusCancelled; the channel is closed

func TestMaxIterationsStopsWithRunError(t *testing.T)
//   Fake always returns a tool call; WithMaxIterations(3) ends in RunError, not forever

func TestOverflowEvictsOldestAndEmitsHistoryEvicted(t *testing.T)
//   WithContextWindow small; HistoryEvicted precedes ModelRequestStarted;
//   the system instruction and the newest user message are still in the request

func TestContextTooSmallForSystemPlusLatestIsAnError(t *testing.T)   // Review Focus 5
//   errors.Is(err, ErrContextTooSmall) on the RunError event; no infinite loop
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./agent/ -run TestTextOnly -v`
Expected: FAIL — `New`, `Run` undefined.

- [ ] **Step 3: Implement `Agent[T]` and its options in `agent/agent.go`**

`New` returns an error when no provider is set. When `reflect.TypeFor[T]().Kind() != reflect.String`, `New` computes the output schema once via `tool.SchemaOf[T]()` and stores it; `Agent[string]` leaves it nil. Defaults: `MaxIterations` 16, `ContextWindow` 0 meaning no eviction.

- [ ] **Step 4: Implement history building and eviction in `agent/history.go`**

```
buildRequest(instructions string, history []model.Message, window int) (model.Request, evicted int, err error)
```
Estimate tokens as `len(text)/4` — Phase 1 does not tokenise, and the spec does not ask it to. Evict oldest-first, never the system instruction and never the newest user message; if those two alone exceed the window, return `ErrContextTooSmall`.

- [ ] **Step 5: Implement the loop in `agent/run.go`**

`Run` starts one goroutine, returns a buffered channel, and closes it on every exit path. Per iteration: emit `ModelRequestStarted`, consume the provider's chunks (text → `RunContent`, tool calls collected), emit `ModelRequestCompleted`, then execute collected calls. A tool call runs with `defer recover()` so a panic becomes `ToolCallError` plus an error tool-result; an unknown or denied tool takes the same path without running anything. Append the assistant message and every tool-result to the store before the next iteration. Terminate when a turn yields no tool calls, emitting `RunCompleted` with `Result` decoded from the output tool call when `T` is not `string`. On `ctx.Err()`, emit `RunCancelled` and `UpdateRun` to `StatusCancelled`.

- [ ] **Step 6: Run the agent tests to verify they pass**

Run: `CGO_ENABLED=0 go test ./agent/ -v` then `CGO_ENABLED=1 go test ./agent/ -race`
Expected: PASS both times, no race reported.

- [ ] **Step 7: Commit**

```bash
git add agent/
git commit -m "feat(agent): Agent[T] and the run loop over a typed event channel"
```

---

### Task 7: SQLite store and the first migration

**Files:**
- Create: `store/sqlite.go`, `store/migrate.go`, `store/migrations/0001_init.sql`
- Test: `store/sqlite_test.go`

**Interfaces:**
- Consumes: Task 5 `session.Store` and `storetest.Run`.
- Produces: `store.OpenSQLite(dsn string) (session.Store, error)`; `store.Migrate(db *sql.DB) error`.

- [ ] **Step 1: Write the failing tests**

```go
func TestSQLiteConformsToStore(t *testing.T) {
	storetest.Run(t, func() session.Store {
		s, err := OpenSQLite("file:" + t.TempDir() + "/t.db")
		if err != nil { t.Fatal(err) }
		return s
	})
}

func TestMigrateIsIdempotent(t *testing.T) {
	// OpenSQLite twice on the same file; second call must not error
}

func TestEventSeqIsUniquePerRun(t *testing.T) {
	// AppendEvent(run, 1) twice must error — the replay contract in spec §9.8
	// depends on seq being unique, so the schema enforces it, not the caller
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./store/ -run TestSQLite -v`
Expected: FAIL — `OpenSQLite` undefined.

- [ ] **Step 3: Write `0001_init.sql`**

Tables `sessions`, `messages`, `runs`, `run_events`. `sessions` and `runs` both carry a nullable `user_id`. `run_events` has `primary key (run_id, seq)` — this is what makes replay-from-sequence sound. Messages store their blocks as a JSON column. A `schema_version` table records the applied version. Index `sessions(user_id, updated)` and `messages(session_id, id)`.

- [ ] **Step 4: Implement `Migrate` and `OpenSQLite`**

Embed the migrations with `//go:embed`. `Migrate` reads `schema_version`, applies anything newer in one transaction, and is safe to call on every open. Open with `_pragma=busy_timeout(5000)` and `_pragma=journal_mode(WAL)`.

- [ ] **Step 5: Run the suite to verify it passes**

Run: `CGO_ENABLED=0 go test ./store/ -v`
Expected: PASS — including every `storetest` subtest, now run twice over.

- [ ] **Step 6: Commit**

```bash
git add store/
git commit -m "feat(store): sqlite store and the first migration"
```

---

### Task 8: The example that proves the phase

**Files:**
- Create: `examples/basic/main.go`
- Create: `README.md`
- Test: `examples/basic/main_test.go`

**Interfaces:**
- Consumes: everything above.
- Produces: nothing; this is the acceptance gate.

- [ ] **Step 1: Write the failing test**

```go
func TestExampleRunsAgainstFakeProvider(t *testing.T) {
	// run() with a model.Fake scripted to call the tool then answer;
	// assert the typed result, and that the session has 4 messages in SQLite
}
```

Factor the example as `run(ctx context.Context, p model.Provider, dbPath string) (Report, error)` so the test drives it with `Fake` and `main` drives it with Anthropic from `ANTHROPIC_API_KEY`.

- [ ] **Step 2: Run the test to verify it fails**

Run: `go test ./examples/basic/ -v`
Expected: FAIL — no Go files.

- [ ] **Step 3: Write the example**

An `Agent[Report]` with one typed tool, a SQLite store, instructions, printing each event as it streams.

- [ ] **Step 4: Verify the whole phase**

Run: `CGO_ENABLED=0 go build ./... && CGO_ENABLED=0 go test ./... && CGO_ENABLED=1 go test ./... -race && go vet ./... && gofmt -l . && go mod tidy && git diff --exit-code go.mod`
Expected: build and tests PASS, no race, no vet output, `gofmt` lists nothing, `go.mod` unchanged by tidy.

- [ ] **Step 5: Run it for real**

Run: `ANTHROPIC_API_KEY=... go run ./examples/basic`
Expected: streamed events, a typed result, and a `.db` file holding the session.

- [ ] **Step 6: Write `README.md` and commit**

The README states what Phase 1 does and does not do, and links the spec and the roadmap. Keep the "not built" list honest and as long as it needs to be.

```bash
git add examples/ README.md
git commit -m "feat: worked example and README for the library core"
```
