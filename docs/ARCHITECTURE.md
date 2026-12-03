# Architecture

`prriskrollback` is a deterministic, zero-dependency Go library and CLI for classifying pull request unified diffs by blast radius and producing actionable rollback plans.

## Components

1. **Unified Diff Parser (`ParseDiff`):** Enforces a 10 MiB size cap and 5,000-file cap, extracting per-file added/removed lines and 1-based line numbers.
2. **Rule Engine (`Analyze`):** Evaluates rules `SK014-R01` through `SK014-R09` deterministically, sorting findings by rule ID, file path, and line number.
3. **Rollback Planner (`buildRollbackPlan`):** Selects the appropriate rollback strategy (`expand-contract`, `flag-off`, `api-version-pin`, `config-restore`, or `revert`) and ordered recovery steps.
4. **Renderers (`FormatJSON`, `FormatMarkdown`):** Produce byte-identical output across runs.
