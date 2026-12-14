# ergon

A Go-native agent framework. `go.mod` sits at the repo root; the core package lives in `ergon/`, implementations in `compactors/`, `models/`, `storages/`.

## Agent skills

### Issue tracker

Issues are tracked in GitHub Issues, through the `gh` CLI. Free features only. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Feature workflow

Issue -> drawing -> branch -> PR -> green CI -> Gunjan merges. No AI attribution in commits or PRs. See `docs/agents/feature-workflow.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.
