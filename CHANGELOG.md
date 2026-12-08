# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

While the major version is 0, the API may break in any release.

## [Unreleased]

### Added

- `model`: the provider seam. Content-block messages, a streamed `Chunk` type,
  the `Provider` interface, and `Fake`, a scripted provider the rest of the
  suite tests against.
- `tool`: typed Go functions become model-callable tools with schemas reflected
  from their argument struct. Every tool declares a `Class` — read, write or
  exec — and a `Gate` decides centrally what may run.
- `agent`: `Agent.Run` drives the model-tool loop and streams typed events. A
  run always ends with exactly one of `RunFinished`, `RunError` or
  `RunCancelled`.
- `agent.Session`: a conversation that remembers. Each `Send` continues the
  previous exchange, carrying tool calls and their results forward. A run that
  does not finish leaves the transcript untouched.
- `provider/anthropic`: the Claude Messages API over Anthropic's official Go SDK.
- `examples/basic`: the loop end to end against the scripted provider, needing
  no API key. `examples/live`: the same agent against the real API.
  `examples/chat`: a multi-turn conversation on the terminal.
