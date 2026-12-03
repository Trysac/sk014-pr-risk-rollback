# Risk Rules Reference

Every rule contributes points once per diff (capped at 100) and maps to a specific rollback strategy.

## SK014-R01 — Destructive SQL Migration

- **What:** Detects `DROP TABLE`, `DROP COLUMN`, `DROP INDEX`, `TRUNCATE`, `ALTER ... TYPE`, or `NOT NULL` without `DEFAULT` in SQL migration diffs.
- **Why:** Destructive DDL locks tables, breaks running application replicas during rolling deploys, and prevents simple `git revert` recovery.
- **Fix:** Use an expand/contract multi-step migration (add nullable column or default first, backfill, switch reads/writes, drop in a later release).
- **Heuristic caveat:** Evaluates added SQL lines statically; does not inspect live table row counts.

## SK014-R02 — Configuration or Infrastructure File Modified

- **What:** Detects changes to `*.tf`, `*.tfvars`, `*.hcl`, `Dockerfile*`, and runtime `*.yaml`/`*.yml` configuration files.
- **Why:** Infrastructure and runtime configuration defects can alter networking, storage, or container boot behavior across all instances.
- **Fix:** Validate with `terraform plan` or staging dry runs and keep the prior state/manifest ready to re-apply.
- **Heuristic caveat:** Matches by file extension and filename convention.

## SK014-R03 — Authentication or Permission Path Modified

- **What:** Detects modifications to files matching `auth`, `rbac`, `jwt`, `oauth`, `oidc`, `acl`, `permission`, or `session`.
- **Why:** Regressions in authentication or authorization can lock out legitimate users or expose protected endpoints.
- **Fix:** Guard behavior changes behind a runtime feature toggle and add negative authorization test cases.
- **Heuristic caveat:** Path-based classification; helper files in `auth/` directories are treated with the same caution.

## SK014-R04 — Public API Contract Modified

- **What:** Detects contract changes in `openapi*.yaml`, `swagger*.yaml`, `*.proto`, `*.graphql`, or removed/changed exported Go signatures.
- **Why:** Breaking contract changes cause immediate deserialization or call failures in downstream consumers.
- **Fix:** Add new fields as optional, version endpoints (`v2`), and keep deprecated fields until consumers migrate.
- **Heuristic caveat:** Line-level signature and schema inspection rather than full AST type-checking across packages.

## SK014-R05 — Major Dependency Version Jump

- **What:** Detects major semver upgrades (`v1.x.y` -> `v2.x.y`) in `go.mod`, `package.json`, `Cargo.toml`, `requirements.txt`, or lockfiles.
- **Why:** Major dependency upgrades often include breaking behavioral or transitive changes.
- **Fix:** Isolate major upgrades in dedicated pull requests with integration test verification.
- **Heuristic caveat:** Compares removed and added semver strings within the same manifest diff.

## SK014-R06 — CI/CD Pipeline Modified

- **What:** Detects changes under `.github/workflows/`, `.circleci/`, `.gitlab-ci.yml`, `Jenkinsfile`, `azure-pipelines.yml`, or `ci/`.
- **Why:** Pipeline changes can skip quality gates, alter release artifacts, or break deployment automation.
- **Fix:** Test workflow changes on a non-default branch and keep deployment jobs pinned.
- **Heuristic caveat:** Flags all workflow edits equally regardless of whether the job is release-critical.

## SK014-R07 — Diff Larger Than 800 Lines

- **What:** Triggers when total added plus removed lines exceed 800.
- **Why:** Large pull requests reduce review thoroughness and increase merge conflict risk during an emergency revert.
- **Fix:** Split the change into smaller, independently deployable pull requests.
- **Heuristic caveat:** Counts all changed lines in the patch, including generated assets if present in the diff.

## SK014-R08 — Production Code Without Test Touched

- **What:** Triggers when production source files are modified without any test file (`*_test.go`, `*.test.*`, `*.spec.*`, `tests/`) in the diff.
- **Why:** Untested production changes raise the likelihood of undetected regressions reaching production.
- **Fix:** Add or update unit and integration tests covering the modified code path.
- **Heuristic caveat:** Verifies presence of test files in the diff rather than measuring line coverage.

## SK014-R09 — High-Risk Change Without Feature Flag

- **What:** Triggers when a high-risk factor (`SK014-R01`, `SK014-R03`, `SK014-R04`, or primary score >= 50) has no feature flag reference in added lines.
- **Why:** Without a runtime kill-switch, mitigating an incident requires a full build and redeploy cycle.
- **Fix:** Wrap the high-risk path in a feature flag check so on-call engineers can disable it within seconds.
- **Heuristic caveat:** Searches added lines for common feature flag identifiers (`featureFlag`, `isEnabled`, `ff_`, etc.).
