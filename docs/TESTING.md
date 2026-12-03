# Testing

- `prriskrollback_test.go`: Exercises the public API (`Analyze`) with various fixture inputs.
- `rules_test.go`: Contains unit tests for each specific rule (SK014-R01 to SK014-R09), asserting score calculations and detection triggers.
- Fixtures: Stored in `testdata/`, each rule has at least one positive (finding detected) and one negative (no finding) case.
- Integration tests: Verify CLI exit codes and output formatting for both JSON and Markdown modes.
- All tests are deterministic: no network calls, no system time dependency, and no environment variable dependence.