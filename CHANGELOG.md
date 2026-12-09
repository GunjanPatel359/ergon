# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

While the major version is 0, the API may break in any release.

## [Unreleased]

### Added

- `model`: the provider seam. `Message`, `Request`, a streamed `Chunk`, the
  `Provider` interface, and `Fake`, a scripted provider the suite tests against.
- `agent`: `Agent.Run` asks one question and streams typed events. A run always
  ends with exactly one of `RunFinished`, `RunError` or `RunCancelled`.
- `agent.Session`: a conversation that remembers. A turn that does not finish
  leaves the transcript untouched.
- `provider/anthropic`: the Claude Messages API over Anthropic's official Go SDK.
- `examples/basic` (no API key), `examples/live`, `examples/chat`.

### Removed

- Tools, the permission gate and the model-tool loop, for now. They return as
  the next layer; the first version is kept at the `with-tools` tag.
