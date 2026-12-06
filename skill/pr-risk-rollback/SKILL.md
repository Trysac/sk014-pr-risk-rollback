---
name: pr-risk-rollback
description: "Classify a pull request by risk from its diff (migrations, config, auth, public API, dependencies) and write a rollback plan. Use before merging or releasing, or when asked about blast radius."
metadata:
  version: "1.0.0"
---

# PR Risk & Rollback (Lite)

Use this skill on your own code changes to classify pull request blast radius from a unified diff and prepare a concrete rollback plan before merging.

## When to Activate

- "What risk does this PR have?"
- "Prepare the rollback plan."
- "Can we merge this today?"
- Pull requests touching SQL migrations, `.tf` infrastructure files, CI workflows, auth modules, or `openapi.yaml`.

## When NOT to use

- Planning the rollout of a whole release across environments: use deploy-plan-rollback.
- Schema changes that must run without downtime: use zero-downtime-migrations for the migration plan itself.
- Public API changes that break consumers: use api-breaking-change-policy for versioning and deprecation.
- A line-by-line code review: the classification reads file paths and diff hunks for risk signals, not correctness.
- Writing release notes for stakeholders: use release-notes-for-stakeholders.

## Agent Flow

1. Capture the unified diff into a patch file (`git diff base...head > pr.patch`).
2. Run `sh skill/pr-risk-rollback/scripts/classify.sh pr.patch` (or `pr-risk-rollback classify --diff pr.patch`).
3. Inspect every triggered rule (`SK014-R01` through `SK014-R09`) and the resulting risk level.
4. Check whether high-risk changes include tests (`SK014-R08`) and a runtime feature toggle (`SK014-R09`).
5. Consult `skill/pr-risk-rollback/references/risk-factors.md` to draft the rollback steps (revert, flag off, inverse migration, or expand/contract).
6. Fill in concrete commands, owner roles, and verification window.
7. Post the risk summary and rollback checklist on the pull request.

## Running the Script Without the CLI

```sh
sh skill/pr-risk-rollback/scripts/classify.sh path/to/pr.patch
```

- Prints findings as `file:line: RULE message`.
- Exits `0` when no risk findings are detected, `1` when findings are present, and `2` on usage or empty input errors.
