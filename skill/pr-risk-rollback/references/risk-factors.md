# PR Risk Factors & Rollback Checklist

## Risk Factor Table

| Rule ID | Factor | Base Level | Rollback Strategy |
|---|---|---|---|
| `SK014-R01` | Destructive SQL migration (`DROP`, `ALTER ... TYPE`, `NOT NULL` without `DEFAULT`) | Critical | Expand/contract or inverse SQL migration |
| `SK014-R02` | Infrastructure or configuration (`*.tf`, `Dockerfile`, `*.yaml`) | Medium | Restore prior config/state and redeploy |
| `SK014-R03` | Authentication, RBAC, or JWT paths (`auth`, `rbac`, `jwt`) | High | Disable feature toggle or revert release |
| `SK014-R04` | Public API contract (`openapi.yaml`, `.proto`, exported signature removal) | High | Pin API version and redeploy previous build |
| `SK014-R05` | Major version upgrade in dependency manifest or lockfile | Medium | Restore lockfile and rebuild artifact |
| `SK014-R06` | CI workflow or pipeline definition changes | Medium | Revert workflow file on default branch |
| `SK014-R07` | Diff exceeds 800 changed lines | Medium | Split PR or prepare full merge-commit revert |
| `SK014-R08` | Production source modified without test files touched | Medium | Add regression tests before merging |
| `SK014-R09` | High-risk change without a runtime feature flag | High | Add kill-switch flag before deployment |

## Pre-Merge Rollback Checklist

- [ ] Can the change be disabled via a runtime feature flag in under 5 minutes?
- [ ] Are database schema changes backward-compatible with the currently running application version?
- [ ] Is the exact revert command (`git revert -m 1 <sha>`) documented with an assigned owner?
- [ ] Are post-rollback verification metrics (error rate, p95 latency, auth success rate) defined?
