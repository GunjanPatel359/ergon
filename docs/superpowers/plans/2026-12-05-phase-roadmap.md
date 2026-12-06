# Phase roadmap

**Spec:** [`../specs/2026-12-05-go-native-agent-runtime-design.md`](../specs/2026-12-05-go-native-agent-runtime-design.md)

Four phases. Each one ends with software that builds, tests green, and does something a user
can see — no phase is only scaffolding for the next.

| Phase | Delivers | Done when |
|---|---|---|
| **1 — Library core** | The agno-shaped `Agent[T]`: content-block messages, reflected tool schemas, the event taxonomy, the run loop with the tool cycle, sessions and runs in SQLite | You can write ~20 lines of Go, run an agent with a tool against Anthropic, get a typed result, and find the session on disk |
| **2 — Runtime** | `/v1/` HTTP + SSE, background-owned runs, attach and replay from a sequence number, the three built-in toolkits (filesystem via `os.Root`, shell, HTTP fetch), the config layer, the serving binary | `./agnogo serve -c agents.yaml` serves an agent you never wrote Go for, with real tools, and `curl` streams it |
| **3 — Reach** | MCP client (streamable-HTTP) with per-server tool classes, OpenAI and OpenAI-compatible providers, Postgres store | One agent, three providers, tools from a third-party MCP server, state in Postgres |
| **4 — Public** | Docs, examples, API-stability statement, CI, cross-compiled release | A stranger can `go get` it and ship a binary without reading the source |

## Why this order

Phase 1 is first because §9.5, §9.7 and §9.11 of the spec all change signatures in code that
already exists in the spike. Every one of them gets more expensive the more code depends on
them, so the type rework leads and the run loop follows it.

Phase 2 is second because the runtime is the project's reason to exist (spec §6, Approach 3).
Shipping the library alone would land us in the anti-goal of being a fourth also-ran library.

Phase 3 is deliberately last of the building phases. MCP is the highest-leverage feature in the
spec, but it is leverage *over tool breadth* — it needs a working `Gate`, registry and run loop
underneath it, all of which are Phase 1.

## A note on where the toolkits landed

Spec §9.7 puts three built-in toolkits in v0.1. They sit in **Phase 2**, not Phase 1, because
the config layer has to name toolkits to wire them, and a serving binary with no real tools is
not worth shipping. Phase 1 proves the tool *mechanism* with one typed tool in its example;
Phase 2 adds the toolkits a user would actually want.

## Deferred past all four

Knowledge/RAG, compaction and semantic memory, teams, workflows, external agent adapters,
stdio MCP, authentication, and the human-in-the-loop approval flow (Phase 1 builds the seam;
the flow itself is v0.2). See spec §10.
