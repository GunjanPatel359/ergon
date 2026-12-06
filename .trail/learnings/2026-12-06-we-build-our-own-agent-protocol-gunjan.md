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
---

## Decided
This is a new Go-native agent framework and runtime, with agno (Python) as a *reference design* only. We define our own types, our own event taxonomy and our own HTTP/SSE surface. We do not try to accept agno's request shapes or reproduce its responses.

The shape we are building is agno's two halves at once: an `Agent` library you embed, and a batteries-included runtime that serves agents over HTTP/SSE.
Reflect Go structs into JSON Schema with `github.com/google/jsonschema-go`.

Two reasons. It is ~6x faster cold (7.2 µs vs 42 µs per schema, 43 allocs vs 284). More importantly, the official MCP Go SDK already depends on it, so our tool types and MCP's tool types are the same types — no conversion layer between a local tool and a remote MCP tool.

## Tried and ruled out
- **Wire-compatibility with agno.** Rejected because parity is a moving target that widens faster than a small team can close it. Between agno 3.1.7 and 3.3.0 alone agno added ~69k lines; its database interface grew from 236 to 251 methods and its runtime from 62 to 98 routes. Chasing that means never shipping anything of our own.
- **A graph-first framework** (nodes, edges, compiled workflows). Rejected as direct competition with Eino, which is funded, mature and already owns that shape in Go. The gap in the Go ecosystem is the *runtime*: Eino, Google ADK Go, Genkit Go and trpc-agent-go are all libraries, and nobody owns the batteries-included runtime shape.
- **Porting agno's 162 tool modules.** Rejected in favour of being an MCP client and surfacing remote tools as ordinary tool values. This is the single biggest scope saver in the design.
`github.com/invopop/jsonschema` v0.14.0. The spike used it and it works fine, but it is slower, allocates far more, and would have forced a translation shim at the MCP boundary for no gain.

## Watch out
Breadth is deliberately capped: 2-3 implementations per extension point (providers, stores, toolkits), then enrich. A PR that adds a fourth provider before the first three are solid is working against the plan.

"Go is faster than Python" is **not** the pitch, and the spec names it as an anti-goal. Measured: framework CPU is microseconds against LLM calls of 1,000-5,000 ms, so Go will not make an agent answer faster. The real wins are cold start (agno's litellm import alone is 2.9-7.5 s, ours is zero), memory (6.6 MB vs 43.6 MB RSS), true parallelism without a GIL, and distribution (a 1.1 GB venv becomes a 4.8 MB static binary).

In the code: the design lives in `docs/superpowers/specs/2026-12-05-go-native-agent-runtime-design.md` (section 4 holds the anti-goals, section 3 the "parity is a moving target" argument). Phasing is in `docs/superpowers/plans/2026-12-05-phase-roadmap.md`.
`google/jsonschema-go` emits `"type": ["null", "array"]` for a Go slice. Strict provider modes reject a union `type`, and they reject `$ref` too. Collapse nullable unions to the single concrete type before any schema reaches a provider, and keep schemas flat.

The shape a provider will accept: `additionalProperties: false`, `required` listing the non-pointer fields, enums and minimum/maximum carried through, no `$ref`.

In the code: the constraint is written into `docs/superpowers/plans/2026-12-05-phase-1-library-core.md` under Global Constraints, and Task 3 of that plan owns the reflection code. A probe test proving the required schema shape is at `~/Desktop/agno-go-poc/tool/schema_probe_test.go` in the throwaway spike.
