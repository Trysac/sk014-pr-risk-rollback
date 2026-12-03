# CLI & Library Usage

`pr-risk-rollback` (also available as `pr-risk`) evaluates a unified diff without network calls, environment reads, or code execution.

## Commands

```bash
pr-risk-rollback classify --diff <file|-> [--format json|md] [--fail-on low|medium|high|critical]
pr-risk-rollback rollback --diff <file|-> [--format md|json]
```

If the subcommand is omitted, `classify` is used by default.

## Flags

| Flag | Default | Description |
|---|---|---|
| `--diff <file\|->` | `-` (stdin) | Path to a unified diff file, or `-` to read from standard input. |
| `--format <json\|md>` | `json` (`md` for `rollback`) | Output format (`json` or `md`). |
| `--fail-on <level>` | any finding | Minimum risk level (`low`, `medium`, `high`, `critical`) that triggers exit code `1`. |

## Exit codes

- `0`: Diff analyzed cleanly with zero findings (or below the configured `--fail-on` threshold).
- `1`: Diff triggered one or more risk findings (or reached the `--fail-on` threshold).
- `2`: Usage or input error (empty diff, non-existent file, oversized diff > 10 MiB, or invalid flag value).
