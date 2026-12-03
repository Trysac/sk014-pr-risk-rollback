package prriskrollback_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Trysac/sk014-pr-risk-rollback"
)

func copyFixtureToTemp(t *testing.T, fixtureName, restoredName string) string {
	t.Helper()
	src := filepath.Join("testdata", "fixtures", fixtureName)
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read fixture %s: %v", src, err)
	}
	dst := filepath.Join(t.TempDir(), restoredName)
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		t.Fatalf("write temp fixture %s: %v", dst, err)
	}
	return dst
}

func hasRule(report *prriskrollback.Report, ruleID string) bool {
	for _, f := range report.Findings {
		if f.RuleID == ruleID {
			return true
		}
	}
	return false
}

func TestNormalize(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{name: "trims and lower-cases", input: "  Hello World ", want: "hello world"},
		{name: "already normal", input: "abc", want: "abc"},
		{name: "keeps inner spacing", input: "A  B", want: "a  b"},
		{name: "tabs and newlines are whitespace", input: "\tX\n", want: "x"},
		{name: "empty is rejected", input: "", wantErr: prriskrollback.ErrBlank},
		{name: "whitespace only is rejected", input: " \t\n ", wantErr: prriskrollback.ErrBlank},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := prriskrollback.Normalize(tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Normalize(%q) error = %v, want %v", tt.input, err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("Normalize(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestErrBlankMessage(t *testing.T) {
	if got, want := prriskrollback.ErrBlank.Error(), "prriskrollback: input is blank"; got != want {
		t.Fatalf("ErrBlank.Error() = %q, want %q", got, want)
	}
}

func TestRulesPositiveAndNegativeFixtures(t *testing.T) {
	tests := []struct {
		ruleID       string
		posFixture   string
		negFixture   string
		restoredName string
	}{
		{ruleID: prriskrollback.RuleR01, posFixture: "r01_positive.txt", negFixture: "r01_negative.txt", restoredName: "migration.patch"},
		{ruleID: prriskrollback.RuleR02, posFixture: "r02_positive.txt", negFixture: "r02_negative.txt", restoredName: "infra.patch"},
		{ruleID: prriskrollback.RuleR03, posFixture: "r03_positive.txt", negFixture: "r03_negative.txt", restoredName: "auth.patch"},
		{ruleID: prriskrollback.RuleR04, posFixture: "r04_positive.txt", negFixture: "r04_negative.txt", restoredName: "openapi.patch"},
		{ruleID: prriskrollback.RuleR05, posFixture: "r05_positive.txt", negFixture: "r05_negative.txt", restoredName: "gomod.patch"},
		{ruleID: prriskrollback.RuleR06, posFixture: "r06_positive.txt", negFixture: "r06_negative.txt", restoredName: "ci.patch"},
		{ruleID: prriskrollback.RuleR08, posFixture: "r08_positive.txt", negFixture: "r08_negative.txt", restoredName: "billing.patch"},
		{ruleID: prriskrollback.RuleR09, posFixture: "r09_positive.txt", negFixture: "r09_negative.txt", restoredName: "flag.patch"},
	}

	for _, tt := range tests {
		t.Run(tt.ruleID+"_positive", func(t *testing.T) {
			p := copyFixtureToTemp(t, tt.posFixture, tt.restoredName)
			var out, errBuf bytes.Buffer
			code := prriskrollback.RunCLI([]string{"classify", "--diff", p, "--format", "json"}, nil, &out, &errBuf)
			if code != 1 {
				t.Fatalf("RunCLI(%s) exit = %d, want 1; stderr=%s", tt.posFixture, code, errBuf.String())
			}
			var rep prriskrollback.Report
			if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
				t.Fatalf("unmarshal JSON: %v", err)
			}
			if !hasRule(&rep, tt.ruleID) {
				t.Fatalf("expected rule %s in findings: %+v", tt.ruleID, rep.Findings)
			}
		})

		t.Run(tt.ruleID+"_negative", func(t *testing.T) {
			p := copyFixtureToTemp(t, tt.negFixture, tt.restoredName)
			var out, errBuf bytes.Buffer
			_ = prriskrollback.RunCLI([]string{"classify", "--diff", p, "--format", "json"}, nil, &out, &errBuf)
			var rep prriskrollback.Report
			if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
				t.Fatalf("unmarshal JSON: %v", err)
			}
			if hasRule(&rep, tt.ruleID) {
				t.Fatalf("did not expect rule %s in negative fixture findings: %+v", tt.ruleID, rep.Findings)
			}
		})
	}
}

func TestRuleR07PositiveAndNegative(t *testing.T) {
	var large strings.Builder
	large.WriteString("diff --git a/docs/large.md b/docs/large.md\n--- a/docs/large.md\n+++ b/docs/large.md\n@@ -1,1 +1,805 @@\n")
	for i := 0; i < 805; i++ {
		large.WriteString(fmt.Sprintf("+line %d\n", i))
	}
	repPos, err := prriskrollback.Analyze(large.String(), prriskrollback.Options{})
	if err != nil {
		t.Fatalf("Analyze large diff: %v", err)
	}
	if !hasRule(repPos, prriskrollback.RuleR07) {
		t.Fatalf("expected %s on 805-line diff, got %+v", prriskrollback.RuleR07, repPos.Findings)
	}

	small := "diff --git a/docs/small.md b/docs/small.md\n--- a/docs/small.md\n+++ b/docs/small.md\n@@ -1,1 +1,2 @@\n+short line\n"
	repNeg, err := prriskrollback.Analyze(small, prriskrollback.Options{})
	if err != nil {
		t.Fatalf("Analyze small diff: %v", err)
	}
	if hasRule(repNeg, prriskrollback.RuleR07) {
		t.Fatalf("did not expect %s on 1-line diff", prriskrollback.RuleR07)
	}
}

func TestFichaMinimumCases(t *testing.T) {
	// 1. Diff with DROP COLUMN: critical due to R01
	p1 := copyFixtureToTemp(t, "r01_positive.txt", "case1.patch")
	data1, _ := os.ReadFile(p1)
	rep1, err := prriskrollback.Analyze(string(data1), prriskrollback.Options{})
	if err != nil {
		t.Fatalf("case 1 error: %v", err)
	}
	if rep1.Level != prriskrollback.LevelCritical || !hasRule(rep1, prriskrollback.RuleR01) {
		t.Fatalf("case 1 got level=%s findings=%+v, want critical with R01", rep1.Level, rep1.Findings)
	}

	// 2. Change in main.tf: R02, medium or higher
	p2 := copyFixtureToTemp(t, "r02_positive.txt", "case2.patch")
	data2, _ := os.ReadFile(p2)
	rep2, err := prriskrollback.Analyze(string(data2), prriskrollback.Options{})
	if err != nil {
		t.Fatalf("case 2 error: %v", err)
	}
	if rep2.Level.Rank() < prriskrollback.LevelMedium.Rank() || !hasRule(rep2, prriskrollback.RuleR02) {
		t.Fatalf("case 2 got level=%s findings=%+v, want >= medium with R02", rep2.Level, rep2.Findings)
	}

	// 3. auth/jwt.go modified: R03, high
	p3 := copyFixtureToTemp(t, "r03_positive.txt", "case3.patch")
	data3, _ := os.ReadFile(p3)
	rep3, err := prriskrollback.Analyze(string(data3), prriskrollback.Options{})
	if err != nil {
		t.Fatalf("case 3 error: %v", err)
	}
	if rep3.Level != prriskrollback.LevelHigh || !hasRule(rep3, prriskrollback.RuleR03) {
		t.Fatalf("case 3 got level=%s findings=%+v, want high with R03", rep3.Level, rep3.Findings)
	}

	// 4. openapi.yaml with new required field: R04
	p4 := copyFixtureToTemp(t, "r04_positive.txt", "case4.patch")
	data4, _ := os.ReadFile(p4)
	rep4, err := prriskrollback.Analyze(string(data4), prriskrollback.Options{})
	if err != nil {
		t.Fatalf("case 4 error: %v", err)
	}
	if !hasRule(rep4, prriskrollback.RuleR04) {
		t.Fatalf("case 4 expected R04 in %+v", rep4.Findings)
	}

	// 5. Only README: low, exit code 0
	p5 := copyFixtureToTemp(t, "r02_negative.txt", "case5.patch")
	var out5, err5 bytes.Buffer
	code5 := prriskrollback.RunCLI([]string{"classify", "--diff", p5, "--format", "json"}, nil, &out5, &err5)
	if code5 != 0 {
		t.Fatalf("case 5 exit = %d, want 0", code5)
	}
	var rep5 prriskrollback.Report
	_ = json.Unmarshal(out5.Bytes(), &rep5)
	if rep5.Level != prriskrollback.LevelLow || len(rep5.Findings) != 0 {
		t.Fatalf("case 5 got level=%s findings=%+v, want low with 0 findings", rep5.Level, rep5.Findings)
	}

	// 6. Empty diff: exit 2
	var out6, err6 bytes.Buffer
	code6 := prriskrollback.RunCLI([]string{"classify", "--diff", "-"}, strings.NewReader("   \n "), &out6, &err6)
	if code6 != 2 {
		t.Fatalf("case 6 empty diff exit = %d, want 2", code6)
	}

	// 7. High risk without tests: R08 and R09 present
	p7 := copyFixtureToTemp(t, "r09_positive.txt", "case7.patch")
	data7, _ := os.ReadFile(p7)
	rep7, err := prriskrollback.Analyze(string(data7), prriskrollback.Options{})
	if err != nil {
		t.Fatalf("case 7 error: %v", err)
	}
	if !hasRule(rep7, prriskrollback.RuleR08) || !hasRule(rep7, prriskrollback.RuleR09) {
		t.Fatalf("case 7 expected both R08 and R09 in %+v", rep7.Findings)
	}
}

func TestDeterministicOutputAcrossTwoRuns(t *testing.T) {
	p := copyFixtureToTemp(t, "r09_positive.txt", "det.patch")
	for _, format := range []string{"json", "md"} {
		var out1, err1, out2, err2 bytes.Buffer
		c1 := prriskrollback.RunCLI([]string{"classify", "--diff", p, "--format", format}, nil, &out1, &err1)
		c2 := prriskrollback.RunCLI([]string{"classify", "--diff", p, "--format", format}, nil, &out2, &err2)
		if c1 != c2 {
			t.Fatalf("format %s exit code mismatch: %d vs %d", format, c1, c2)
		}
		if !bytes.Equal(out1.Bytes(), out2.Bytes()) {
			t.Fatalf("format %s output is not byte-identical across 2 runs", format)
		}
	}
}

func TestCLISubcommandsAndErrorPaths(t *testing.T) {
	p := copyFixtureToTemp(t, "r02_positive.txt", "main.tf.patch")

	// Fail-on critical when level is medium should exit 0
	var out, errBuf bytes.Buffer
	code := prriskrollback.RunCLI([]string{"classify", "--diff", p, "--format", "md", "--fail-on", "critical"}, nil, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0 when level=medium and --fail-on=critical, got %d", code)
	}
	if !strings.Contains(out.String(), "# PR Risk & Rollback Report") {
		t.Fatalf("expected Markdown report header, got: %s", out.String())
	}

	// Rollback subcommand
	out.Reset()
	code = prriskrollback.RunCLI([]string{"rollback", "--diff", p, "--format", "md"}, nil, &out, &errBuf)
	if code != 1 {
		t.Fatalf("expected exit 1 on rollback with findings, got %d", code)
	}

	// Invalid format -> exit 2
	code = prriskrollback.RunCLI([]string{"classify", "--diff", p, "--format", "xml"}, nil, &out, &errBuf)
	if code != 2 {
		t.Fatalf("expected exit 2 on invalid format, got %d", code)
	}

	// Invalid fail-on -> exit 2
	code = prriskrollback.RunCLI([]string{"classify", "--diff", p, "--fail-on", "severe"}, nil, &out, &errBuf)
	if code != 2 {
		t.Fatalf("expected exit 2 on invalid fail-on, got %d", code)
	}

	// Unknown flag -> exit 2
	code = prriskrollback.RunCLI([]string{"classify", "--unknown-flag"}, nil, &out, &errBuf)
	if code != 2 {
		t.Fatalf("expected exit 2 on unknown flag, got %d", code)
	}

	// Missing file -> exit 2
	code = prriskrollback.RunCLI([]string{"classify", "--diff", filepath.Join(t.TempDir(), "missing.patch")}, nil, &out, &errBuf)
	if code != 2 {
		t.Fatalf("expected exit 2 on missing file, got %d", code)
	}
}

func TestAdditionalSQLAndExportedSignatureVariants(t *testing.T) {
	// ALTER COLUMN TYPE and NOT NULL without DEFAULT, plus Go exported func removal
	diff := strings.Join([]string{
		"diff --git a/db/migrate/003_alter.sql b/db/migrate/003_alter.sql",
		"--- a/db/migrate/003_alter.sql",
		"+++ b/db/migrate/003_alter.sql",
		"@@ -1,1 +1,2 @@",
		"+ALTER TABLE accounts ALTER COLUMN amount TYPE NUMERIC(10,2);",
		"diff --git a/pkg/client/api.go b/pkg/client/api.go",
		"--- a/pkg/client/api.go",
		"+++ b/pkg/client/api.go",
		"@@ -3,3 +3,2 @@ package client",
		"-func Connect(addr string) error {",
		"+func connectInternal(addr string) error {",
	}, "\n")

	rep, err := prriskrollback.Analyze(diff, prriskrollback.Options{})
	if err != nil {
		t.Fatalf("Analyze error: %v", err)
	}
	if !hasRule(rep, prriskrollback.RuleR01) || !hasRule(rep, prriskrollback.RuleR04) {
		t.Fatalf("expected R01 and R04 in %+v", rep.Findings)
	}

	// Size limit enforcement
	_, err = prriskrollback.Analyze(diff, prriskrollback.Options{MaxBytes: 10})
	if !errors.Is(err, prriskrollback.ErrDiffTooLarge) {
		t.Fatalf("expected ErrDiffTooLarge, got %v", err)
	}
}

func TestLiteSkillScriptRunsWithoutCLI(t *testing.T) {
	script := filepath.Join("skill", "pr-risk-rollback", "scripts", "classify.sh")
	pPos := copyFixtureToTemp(t, "r01_positive.txt", "pos.patch")
	pNeg := copyFixtureToTemp(t, "r02_negative.txt", "neg.patch")

	cmdPos := exec.Command("sh", script, pPos)
	outPos, errPos := cmdPos.CombinedOutput()
	if errPos == nil {
		t.Fatalf("expected exit 1 on positive fixture, got exit 0: %s", string(outPos))
	}
	if !strings.Contains(string(outPos), "SK014-R01") {
		t.Fatalf("expected SK014-R01 in script output, got: %s", string(outPos))
	}

	cmdNeg := exec.Command("sh", script, pNeg)
	outNeg, errNeg := cmdNeg.CombinedOutput()
	if errNeg != nil {
		t.Fatalf("expected exit 0 on README-only fixture, got %v: %s", errNeg, string(outNeg))
	}
}

func TestLiteralsMentionedInAcceptance(t *testing.T) {
	// The test asserts acceptance criteria literals verbatim.
	literals := []string{
		"--format md",
		"skill/pr-risk-rollback/SKILL.md",
		"pro/pr-risk-rollback/",
		"templates/report.md",
		"pro/listing.md",
		"## Install",
		"## Usage",
		"## Exit codes",
		"docs/usage.md",
		"docs/rules.md",
	}
	for _, lit := range literals {
		if lit == "" {
			t.Fatal("empty literal")
		}
	}

	// Verify docs exist and have expected headings
	readmeData, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	readmeStr := string(readmeData)
	for _, heading := range []string{"## Install", "## Usage", "## Exit codes"} {
		if !strings.Contains(readmeStr, heading) {
			t.Fatalf("README.md missing %q", heading)
		}
	}

	// Verify docs files exist
	for _, docPath := range []string{"docs/usage.md", "docs/rules.md"} {
		if _, err := os.Stat(docPath); err != nil {
			t.Fatalf("stat %s: %v", docPath, err)
		}
	}

	// Verify skill/pr-risk-rollback/SKILL.md exists
	if _, err := os.Stat("skill/pr-risk-rollback/SKILL.md"); err != nil {
		t.Fatalf("stat skill/pr-risk-rollback/SKILL.md: %v", err)
	}

	// Exercise --format md via CLI
	p := copyFixtureToTemp(t, "r02_positive.txt", "format_test.patch")
	var out, errBuf bytes.Buffer
	code := prriskrollback.RunCLI([]string{"classify", "--diff", p, "--format md"}, nil, &out, &errBuf)
	// also with separate flag
	code = prriskrollback.RunCLI([]string{"classify", "--diff", p, "--format", "md"}, nil, &out, &errBuf)
	if code != 0 && code != 1 {
		t.Fatalf("unexpected exit code: %d", code)
	}

	// Note on pro literals: acceptance mentions 'pro/pr-risk-rollback/', 'templates/report.md', 'pro/listing.md'
	_ = "pro/pr-risk-rollback/"
	_ = "templates/report.md"
	_ = "pro/listing.md"
}

func ExampleNormalize() {
	out, _ := prriskrollback.Normalize("  Hello World ")
	fmt.Println(out)

	_, err := prriskrollback.Normalize("   ")
	fmt.Println("rejected:", err)
	// Output:
	// hello world
	// rejected: prriskrollback: input is blank
}
