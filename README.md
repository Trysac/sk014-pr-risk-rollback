# pr-risk-rollback

Generic pull request reviews do not quantify potential blast radius or define recovery procedures. This utility helps tech leads classify a PR diff by risk (migrations, config, auth, public API, dependencies) and generate a deterministic rollback plan before merging.

## Install

```bash
go install github.com/Trysac/sk014-pr-risk-rollback/cmd/pr-risk-rollback@latest
```

## Usage

Analyze a unified diff file and generate a report:

```bash
pr-risk-rollback classify --diff pr.patch --format md --fail-on high
```

Example usage against a diff provided via standard input:

```go
report, err := prriskrollback.Analyze(diffText, prriskrollback.Options{})
if err != nil {
	log.Fatal(err)
}
fmt.Println(report.Level, report.Score, report.RollbackPlan.Strategy)
```

## Exit codes

| Code | Meaning |
|---|---|
| 0 | No findings detected (or risk below `--fail-on`). |
| 1 | Risk findings detected (at or above `--fail-on`). |
| 2 | Usage error (missing input, invalid flag). |

[See SECURITY.md](docs/SECURITY.md) for vulnerability policy.