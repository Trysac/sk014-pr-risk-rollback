# Project record

## Objective

Classify a pull request by risk from its diff (migrations, config, auth, public API, dependencies) and write a rollback plan. Use before merging or releasing, or when asked about blast radius.

## Scope

- Parsing unified diffs from files or stdin.
- Classifying risk based on rules SK014-R01 through SK014-R09.
- Generating deterministic rollback strategies: `revert`, `flag-off`, `migration-reversal`, or `expand-contract`.
- Outputting findings in JSON or Markdown.

## Out of Scope

- Line-by-line code logic review.
- Automated approval of the pull request.
- Execution of the rollback procedure.

## Factory run sk014 (measured from API usage)

| Date (UTC) | Phase | Model | Batch | Input | Output | Cache write | Cache read | Cost (USD) |
|---|---|---|---|---|---|---|---|---|
| 2026-12-03 | generation | google/gemini-4-argon | yes | 6432 | 34341 | 0 | 0 | 0.7125 |
| 2026-12-03 | generation | google/gemini-4-argon | yes | 6637 | 33108 | 0 | 0 | 0.6887 |
| 2026-12-03 | fix-1 | google/gemini-3.8-flash | no | 39534 | 989 | 0 | 68798 | 0.0385 |
| 2026-12-03 | fix-2 | google/gemini-3.8-flash | no | 52002 | 901 | 0 | 169538 | 0.0551 |
| 2026-12-03 | audit | google/gemini-3.8-flash | no | 138449 | 751 | 0 | 519426 | 0.1456 |
| 2026-12-03 | threat-model | google/gemini-3.8-flash | no | 39833 | 294 | 0 | 16639 | 0.0322 |
| 2026-12-03 | docs | google/gemini-3.1-flash-lite | no | 5688 | 863 | 0 | 0 | 0.0027 |

Total: $1.6754. Prices: vertex line, as measured by its adapter. Providers serve the current version of each model id, so the date tells which version answered; versions, launch stages and price sources per line are in the factory's model register (docs/MODELS.md).
