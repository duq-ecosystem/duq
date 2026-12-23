## Context

`openspec/specs/*/spec.md` defines `Pipeline:` scenarios that are supposed to be verified automatically by unit tests, integration tests, `.golangci.yaml` rules, or `.github/workflows/ci.yaml` steps.

## Decisions

1. **Four held forms**: A `Pipeline:` scenario title is held when it appears in any `*_test.go` as `func TestPipeline<Title>(`, `Pipeline_<Title>`, or `// Pipeline: <title>.` (trailing period optional), or in `.golangci.yaml` or `.github/workflows/ci.yaml` as `# Pipeline: <title>`.
2. **Normalization**: Titles are compared by ASCII letters and digits only, case-insensitively, so Go identifiers and prose titles match without fragile punctuation rules.
3. **Pure file check**: `test/specs/specs_test.go` reads files through `io/fs.FS` (`os.DirFS` for the repository, `testing/fstest.MapFS` for its own synthetic unit tests), starts nothing, and runs in `-short` mode.
4. **Global uniqueness**: Duplicate scenario titles across all `openspec/specs/*/spec.md` fail with both file paths and line numbers so every scenario has an unambiguous identity.
