# Feature workflow

Every change to ergon follows the same road, whether a human or an agent drives:

1. **An issue says why.** Bugs and feature ideas are GitHub issues (see
   `issue-tracker.md`). Ideas borrowed from agno or pi name the source file
   they were studied from.
2. **A drawing says what.** The step is drawn on the Excalidraw canvas and in
   `docs/ergon-so-far.png` before any code. Nothing is built that is not drawn.
3. **A branch and a pull request say how.** Branch `step<N>-<short-name>`,
   one step per PR. The PR body links the issue and names the drawing section.
4. **CI must be green**: gofmt, go vet, `go test -race`, golangci-lint —
   the same four checks run locally.
5. **Gunjan merges.** Nobody else, agents included.

## The scout

A daily audit job (Jenkins, a clone of `burrowg-analysis`) reads ergon and
compares it against agno (`~/Desktop/agno`) and pi, then files issues labeled
`ai-pipeline` plus `ai-feature` or `ai-bug`. Close an unwanted suggestion;
the audit does not repeat a closed one.

## Commit style

Short subject in the step's voice (`step 9: retries`), body says why.
No AI attribution lines of any kind - no Co-Authored-By, no "Generated with".
