package prriskrollback

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Default limits enforced on untrusted diff input.
const (
	MaxDiffBytes = 10 * 1024 * 1024
	MaxDiffFiles = 5000
)

// ErrorCode identifies the machine-readable category of an [Error].
type ErrorCode string

const (
	ErrCodeBlank        ErrorCode = "ERR_BLANK"
	ErrCodeEmptyDiff    ErrorCode = "ERR_EMPTY_DIFF"
	ErrCodeDiffTooLarge ErrorCode = "ERR_DIFF_TOO_LARGE"
	ErrCodeUsage        ErrorCode = "ERR_USAGE"
)

// Error is the structured error returned by package operations.
type Error struct {
	Code    ErrorCode
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string {
	return fmt.Sprintf("prriskrollback [%s]: %s", e.Code, e.Message)
}

// Is supports errors.Is comparisons against sentinel errors.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	if !ok {
		return false
	}
	return e.Code == t.Code
}

// Exported sentinel errors.
var (
	ErrBlank        = errors.New("prriskrollback: input is blank")
	ErrEmptyDiff    = &Error{Code: ErrCodeEmptyDiff, Message: "diff input is empty or contains no file changes"}
	ErrDiffTooLarge = &Error{Code: ErrCodeDiffTooLarge, Message: "diff input exceeds size or file count limit"}
	ErrUsage        = &Error{Code: ErrCodeUsage, Message: "invalid command usage"}
)

func newError(code ErrorCode, msg string) *Error {
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return &Error{Code: code, Message: msg}
}

// Normalize trims surrounding whitespace and lower-cases text.
//
// Blank input is rejected with [ErrBlank] instead of returning an empty string.
func Normalize(text string) (string, error) {
	if len(text) > MaxDiffBytes {
		return "", ErrDiffTooLarge
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", ErrBlank
	}
	return strings.ToLower(trimmed), nil
}

// RiskLevel represents the classified blast-radius level of a pull request.
type RiskLevel string

const (
	LevelLow      RiskLevel = "low"
	LevelMedium   RiskLevel = "medium"
	LevelHigh     RiskLevel = "high"
	LevelCritical RiskLevel = "critical"
)

// Rank returns the numeric ordering of a [RiskLevel] (low=0 .. critical=3).
func (l RiskLevel) Rank() int {
	switch l {
	case LevelLow:
		return 0
	case LevelMedium:
		return 1
	case LevelHigh:
		return 2
	case LevelCritical:
		return 3
	default:
		return -1
	}
}

// ParseRiskLevel parses a risk level string.
func ParseRiskLevel(raw string) (RiskLevel, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "low":
		return LevelLow, nil
	case "medium":
		return LevelMedium, nil
	case "high":
		return LevelHigh, nil
	case "critical":
		return LevelCritical, nil
	default:
		return "", newError(ErrCodeUsage, fmt.Sprintf("invalid risk level %q (want low, medium, high, or critical)", raw))
	}
}

// Rule identifiers defined by SK014.
const (
	RuleR01 = "SK014-R01"
	RuleR02 = "SK014-R02"
	RuleR03 = "SK014-R03"
	RuleR04 = "SK014-R04"
	RuleR05 = "SK014-R05"
	RuleR06 = "SK014-R06"
	RuleR07 = "SK014-R07"
	RuleR08 = "SK014-R08"
	RuleR09 = "SK014-R09"
)

// Finding represents a single risk factor triggered by a diff.
type Finding struct {
	RuleID   string `json:"rule_id"`
	Severity string `json:"severity"`
	Points   int    `json:"points"`
	Category string `json:"category"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Message  string `json:"message"`
}

// RollbackPlan describes how to safely undo a pull request if an incident occurs.
type RollbackPlan struct {
	Strategy      string   `json:"strategy"`
	WindowMinutes int      `json:"window_minutes"`
	OwnerRole     string   `json:"owner_role"`
	Steps         []string `json:"steps"`
	Verification  []string `json:"verification"`
}

// Report contains the deterministic risk classification and rollback plan.
type Report struct {
	Level        RiskLevel    `json:"level"`
	Score        int          `json:"score"`
	Summary      string       `json:"summary"`
	Findings     []Finding    `json:"findings"`
	RollbackPlan RollbackPlan `json:"rollback_plan"`
}

// DiffLine is a single added or removed line with its 1-based line number.
type DiffLine struct {
	Line int
	Text string
}

// FileDiff holds the parsed changes for one file in a unified diff.
type FileDiff struct {
	Path         string
	OldPath      string
	NewPath      string
	AddedLines   []DiffLine
	RemovedLines []DiffLine
}

// ParsedDiff holds all file changes extracted from a unified diff.
type ParsedDiff struct {
	Files        []FileDiff
	TotalAdded   int
	TotalRemoved int
}

// Options configures diff parsing and analysis.
type Options struct {
	MaxBytes int
	MaxFiles int
}

var (
	reHunkHeader = regexp.MustCompile(`^@@\s+-(\d+)(?:,\d+)?\s+\+(\d+)(?:,\d+)?\s+@@`)
	reDropSQL    = regexp.MustCompile(`(?i)\b(DROP\s+(TABLE|COLUMN|INDEX|SCHEMA|CONSTRAINT|VIEW|TYPE)\b|ALTER\s+TABLE\b[^;]*\bDROP\s+(COLUMN|CONSTRAINT)\b|TRUNCATE\s+TABLE\b)`)
	reAlterType  = regexp.MustCompile(`(?i)\bALTER\s+(TABLE\s+\S+\s+)?(ALTER\s+COLUMN\s+|ALTER\s+|MODIFY\s+COLUMN\s+|MODIFY\s+)\S+\s+(SET\s+DATA\s+)?TYPE\b`)
	reNotNullSQL = regexp.MustCompile(`(?i)\b(ADD\s+COLUMN|ADD|ALTER\s+COLUMN)\b[^;]*\bNOT\s+NULL\b`)
	reDefaultSQL = regexp.MustCompile(`(?i)\bDEFAULT\b`)
	reGoExported = regexp.MustCompile(`^(func\s+(?:\([^)]+\)\s+)?([A-Z]\w*)\s*\(.*|type\s+([A-Z]\w*)\s+.*)$`)
	reSemverDep  = regexp.MustCompile(`^\s*["]?([A-Za-z0-9_./@-]+?)(?:/v\d+)?["]?\s*(?:[:=]+|\s+)\s*["'\^~v=]*(\d+)\.(\d+)\.(\d+)`)
	reFeatureFlg = regexp.MustCompile(`(?i)(feature_flag|featureflag|flag\.|flags\.|isenabled\(|is_enabled\(|ff_|enable_|featuretoggle|launchdarkly|unleash|openfeature|flipt|withflag)`)
)

// ParseDiff parses a unified diff into a [ParsedDiff] while enforcing size limits.
func ParseDiff(raw string, opts Options) (*ParsedDiff, error) {
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = MaxDiffBytes
	}
	maxFiles := opts.MaxFiles
	if maxFiles <= 0 {
		maxFiles = MaxDiffFiles
	}
	if len(raw) > maxBytes {
		return nil, ErrDiffTooLarge
	}
	if strings.TrimSpace(raw) == "" {
		return nil, ErrEmptyDiff
	}

	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	var files []FileDiff
	var current *FileDiff
	oldLine := 1
	newLine := 1
	totalAdded := 0
	totalRemoved := 0

	flushCurrent := func() {
		if current != nil && current.Path != "" {
			files = append(files, *current)
		}
		current = nil
	}

	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flushCurrent()
			parts := strings.Fields(line)
			current = &FileDiff{}
			if len(parts) >= 4 {
				current.OldPath = cleanDiffPath(parts[2])
				current.NewPath = cleanDiffPath(parts[3])
				current.Path = current.NewPath
				if current.Path == "" || current.Path == "/dev/null" {
					current.Path = current.OldPath
				}
			}
			oldLine = 1
			newLine = 1
			if len(files)+1 > maxFiles {
				return nil, ErrDiffTooLarge
			}

		case strings.HasPrefix(line, "--- "):
			p := cleanDiffPath(strings.TrimSpace(strings.TrimPrefix(line, "--- ")))
			if current == nil {
				current = &FileDiff{OldPath: p, Path: p}
				oldLine = 1
				newLine = 1
				if len(files)+1 > maxFiles {
					return nil, ErrDiffTooLarge
				}
			} else {
				current.OldPath = p
				if current.Path == "" {
					current.Path = p
				}
			}

		case strings.HasPrefix(line, "+++ "):
			p := cleanDiffPath(strings.TrimSpace(strings.TrimPrefix(line, "+++ ")))
			if current == nil {
				current = &FileDiff{NewPath: p, Path: p}
				oldLine = 1
				newLine = 1
			} else {
				current.NewPath = p
				if p != "" && p != "/dev/null" {
					current.Path = p
				}
			}

		case strings.HasPrefix(line, "@@"):
			if m := reHunkHeader.FindStringSubmatch(line); len(m) == 3 {
				if v, err := strconv.Atoi(m[1]); err == nil && v > 0 {
					oldLine = v
				}
				if v, err := strconv.Atoi(m[2]); err == nil && v > 0 {
					newLine = v
				}
			}

		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			if current != nil {
				current.AddedLines = append(current.AddedLines, DiffLine{
					Line: newLine,
					Text: line[1:],
				})
				newLine++
				totalAdded++
			}

		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			if current != nil {
				current.RemovedLines = append(current.RemovedLines, DiffLine{
					Line: oldLine,
					Text: line[1:],
				})
				oldLine++
				totalRemoved++
			}

		case strings.HasPrefix(line, " "):
			oldLine++
			newLine++
		}
	}
	flushCurrent()

	if len(files) == 0 {
		return nil, ErrEmptyDiff
	}

	return &ParsedDiff{
		Files:        files,
		TotalAdded:   totalAdded,
		TotalRemoved: totalRemoved,
	}, nil
}

func cleanDiffPath(raw string) string {
	if idx := strings.IndexByte(raw, '\t'); idx >= 0 {
		raw = raw[:idx]
	}
	raw = strings.TrimSpace(raw)
	if raw == "/dev/null" {
		return raw
	}
	raw = strings.TrimPrefix(raw, "a/")
	raw = strings.TrimPrefix(raw, "b/")
	return filepath.ToSlash(raw)
}

// Analyze classifies a unified diff string and builds a complete [Report].
func Analyze(rawDiff string, opts Options) (*Report, error) {
	parsed, err := ParseDiff(rawDiff, opts)
	if err != nil {
		return nil, err
	}

	var findings []Finding
	hasTestFile := false
	hasProdCode := false
	firstProdFile := ""
	firstProdLine := 1
	hasFeatureFlag := false

	for _, f := range parsed.Files {
		if isTestFile(f.Path) {
			hasTestFile = true
		} else if isProductionCodeFile(f.Path) {
			if !hasProdCode {
				hasProdCode = true
				firstProdFile = f.Path
				firstProdLine = firstLineOf(f)
			}
		}

		for _, al := range f.AddedLines {
			if reFeatureFlg.MatchString(al.Text) {
				hasFeatureFlag = true
			}
		}

		if finding, ok := checkR01(f); ok {
			findings = append(findings, finding)
		}
		if finding, ok := checkR02(f); ok {
			findings = append(findings, finding)
		}
		if finding, ok := checkR03(f); ok {
			findings = append(findings, finding)
		}
		if finding, ok := checkR04(f); ok {
			findings = append(findings, finding)
		}
		if finding, ok := checkR05(f); ok {
			findings = append(findings, finding)
		}
		if finding, ok := checkR06(f); ok {
			findings = append(findings, finding)
		}
	}

	if parsed.TotalAdded+parsed.TotalRemoved > 800 {
		findings = append(findings, Finding{
			RuleID:   RuleR07,
			Severity: "warning",
			Points:   25,
			Category: "size",
			File:     parsed.Files[0].Path,
			Line:     firstLineOf(parsed.Files[0]),
			Message:  fmt.Sprintf("diff modifies %d lines (> 800 line threshold), increasing review and rollback blast radius", parsed.TotalAdded+parsed.TotalRemoved),
		})
	}

	if hasProdCode && !hasTestFile {
		findings = append(findings, Finding{
			RuleID:   RuleR08,
			Severity: "warning",
			Points:   15,
			Category: "testing",
			File:     firstProdFile,
			Line:     firstProdLine,
			Message:  "production code modified without any accompanying test file in the diff",
		})
	}

	primaryScore, highRiskAnchor := computePrimaryRisk(findings)
	if (primaryScore >= 50 || highRiskAnchor != nil) && !hasFeatureFlag {
		anchorFile := parsed.Files[0].Path
		anchorLine := firstLineOf(parsed.Files[0])
		if highRiskAnchor != nil {
			anchorFile = highRiskAnchor.File
			anchorLine = highRiskAnchor.Line
		}
		findings = append(findings, Finding{
			RuleID:   RuleR09,
			Severity: "error",
			Points:   15,
			Category: "feature-flag",
			File:     anchorFile,
			Line:     anchorLine,
			Message:  "high-risk change introduced without a feature flag or runtime kill-switch guard",
		})
	}

	sortFindings(findings)
	score, level := scoreAndClassify(findings)
	plan := buildRollbackPlan(level, findings)

	summary := fmt.Sprintf("Risk level %s (score %d/100) with %d finding(s).", level, score, len(findings))
	return &Report{
		Level:        level,
		Score:        score,
		Summary:      summary,
		Findings:     findings,
		RollbackPlan: plan,
	}, nil
}

func firstLineOf(f FileDiff) int {
	if len(f.AddedLines) > 0 {
		return f.AddedLines[0].Line
	}
	if len(f.RemovedLines) > 0 {
		return f.RemovedLines[0].Line
	}
	return 1
}

func isSQLMigrationFile(path string) bool {
	lp := strings.ToLower(path)
	return strings.HasSuffix(lp, ".sql") ||
		strings.Contains(lp, "migrations/") ||
		strings.Contains(lp, "db/migrate/") ||
		strings.Contains(lp, "alembic/versions/")
}

func stripSQLComment(line string) string {
	if idx := strings.Index(line, "--"); idx >= 0 {
		return line[:idx]
	}
	return line
}

func checkR01(f FileDiff) (Finding, bool) {
	if !isSQLMigrationFile(f.Path) {
		return Finding{}, false
	}
	for _, al := range f.AddedLines {
		clean := strings.TrimSpace(stripSQLComment(al.Text))
		if clean == "" {
			continue
		}
		if reDropSQL.MatchString(clean) {
			return Finding{
				RuleID:   RuleR01,
				Severity: "error",
				Points:   85,
				Category: "migration",
				File:     f.Path,
				Line:     al.Line,
				Message:  "destructive SQL migration statement (DROP/TRUNCATE) prevents clean rollback without data loss",
			}, true
		}
		if reAlterType.MatchString(clean) {
			return Finding{
				RuleID:   RuleR01,
				Severity: "error",
				Points:   85,
				Category: "migration",
				File:     f.Path,
				Line:     al.Line,
				Message:  "destructive SQL column type alteration (ALTER ... TYPE) locks table and risks truncation",
			}, true
		}
		if reNotNullSQL.MatchString(clean) && !reDefaultSQL.MatchString(clean) {
			return Finding{
				RuleID:   RuleR01,
				Severity: "error",
				Points:   85,
				Category: "migration",
				File:     f.Path,
				Line:     al.Line,
				Message:  "NOT NULL constraint added without DEFAULT breaks backward compatibility with running replicas",
			}, true
		}
	}
	return Finding{}, false
}

func checkR02(f FileDiff) (Finding, bool) {
	if isCIFile(f.Path) || isAPISpecFile(f.Path) || isDependencyFile(f.Path) {
		return Finding{}, false
	}
	lp := strings.ToLower(f.Path)
	base := strings.ToLower(filepath.Base(f.Path))
	isInfraOrCfg := strings.HasSuffix(lp, ".tf") ||
		strings.HasSuffix(lp, ".tfvars") ||
		strings.HasSuffix(lp, ".hcl") ||
		base == "dockerfile" ||
		strings.HasPrefix(base, "dockerfile.") ||
		strings.HasSuffix(lp, ".yaml") ||
		strings.HasSuffix(lp, ".yml")
	if !isInfraOrCfg {
		return Finding{}, false
	}
	return Finding{
		RuleID:   RuleR02,
		Severity: "warning",
		Points:   25,
		Category: "config",
		File:     f.Path,
		Line:     firstLineOf(f),
		Message:  "infrastructure or runtime configuration file modified; requires state or config rollback plan",
	}, true
}

func checkR03(f FileDiff) (Finding, bool) {
	if isTestFile(f.Path) || isDocFile(f.Path) {
		return Finding{}, false
	}
	lp := strings.ToLower(f.Path)
	tokens := strings.FieldsFunc(lp, func(r rune) bool {
		return r == '/' || r == '_' || r == '-' || r == '.'
	})
	for _, tok := range tokens {
		switch tok {
		case "auth", "authn", "authz", "rbac", "jwt", "oauth", "oidc", "acl", "permission", "permissions", "session":
			return Finding{
				RuleID:   RuleR03,
				Severity: "error",
				Points:   50,
				Category: "auth",
				File:     f.Path,
				Line:     firstLineOf(f),
				Message:  "authentication, token, or permission enforcement path modified",
			}, true
		}
	}
	return Finding{}, false
}

func isAPISpecFile(path string) bool {
	lp := strings.ToLower(path)
	base := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(lp, ".proto") || strings.HasSuffix(lp, ".graphql") || strings.HasSuffix(lp, ".gql") {
		return true
	}
	if (strings.Contains(base, "openapi") || strings.Contains(base, "swagger")) &&
		(strings.HasSuffix(base, ".yaml") || strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".json")) {
		return true
	}
	return false
}

func checkR04(f FileDiff) (Finding, bool) {
	if isAPISpecFile(f.Path) {
		for _, al := range f.AddedLines {
			t := strings.TrimSpace(al.Text)
			if strings.HasPrefix(t, "#") || strings.HasPrefix(t, "//") || t == "" {
				continue
			}
			l := strings.ToLower(t)
			if strings.HasPrefix(l, "description:") || strings.HasPrefix(l, "summary:") || strings.HasPrefix(l, "title:") {
				continue
			}
			return Finding{
				RuleID:   RuleR04,
				Severity: "error",
				Points:   50,
				Category: "public-api",
				File:     f.Path,
				Line:     al.Line,
				Message:  "public API specification contract modified (schema, required field, or RPC change)",
			}, true
		}
		if len(f.RemovedLines) > 0 {
			return Finding{
				RuleID:   RuleR04,
				Severity: "error",
				Points:   50,
				Category: "public-api",
				File:     f.Path,
				Line:     f.RemovedLines[0].Line,
				Message:  "public API specification lines removed; potential breaking change for clients",
			}, true
		}
		return Finding{}, false
	}

	if strings.HasSuffix(strings.ToLower(f.Path), ".go") && !isTestFile(f.Path) {
		addedSigs := make(map[string]bool, len(f.AddedLines))
		for _, al := range f.AddedLines {
			sig := normalizeGoSignature(al.Text)
			if sig != "" {
				addedSigs[sig] = true
			}
		}
		for _, rl := range f.RemovedLines {
			sig := normalizeGoSignature(rl.Text)
			if sig != "" && !addedSigs[sig] {
				return Finding{
					RuleID:   RuleR04,
					Severity: "error",
					Points:   50,
					Category: "public-api",
					File:     f.Path,
					Line:     rl.Line,
					Message:  "exported symbol signature removed or altered in public package",
				}, true
			}
		}
	}
	return Finding{}, false
}

func normalizeGoSignature(line string) string {
	trimmed := strings.TrimSpace(line)
	if !reGoExported.MatchString(trimmed) {
		return ""
	}
	trimmed = strings.TrimSuffix(trimmed, "{")
	return strings.TrimSpace(trimmed)
}

func isDependencyFile(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	switch base {
	case "go.mod", "go.sum", "package.json", "package-lock.json", "yarn.lock",
		"pnpm-lock.yaml", "cargo.toml", "cargo.lock", "pyproject.toml",
		"poetry.lock", "requirements.txt", "gemfile.lock", "composer.lock", "pom.xml":
		return true
	}
	return strings.HasSuffix(base, ".lock")
}

func checkR05(f FileDiff) (Finding, bool) {
	if !isDependencyFile(f.Path) {
		return Finding{}, false
	}
	removedMajor := make(map[string]int)
	for _, rl := range f.RemovedLines {
		if pkg, maj, ok := parseDepMajor(rl.Text); ok {
			if prev, exists := removedMajor[pkg]; !exists || maj < prev {
				removedMajor[pkg] = maj
			}
		}
	}
	for _, al := range f.AddedLines {
		if pkg, maj, ok := parseDepMajor(al.Text); ok {
			if oldMaj, exists := removedMajor[pkg]; exists && maj > oldMaj {
				return Finding{
					RuleID:   RuleR05,
					Severity: "warning",
					Points:   30,
					Category: "dependencies",
					File:     f.Path,
					Line:     al.Line,
					Message:  fmt.Sprintf("dependency %s upgraded across major version (v%d -> v%d)", pkg, oldMaj, maj),
				}, true
			}
		}
	}
	return Finding{}, false
}

func parseDepMajor(line string) (string, int, bool) {
	m := reSemverDep.FindStringSubmatch(strings.TrimSpace(line))
	if len(m) < 3 {
		return "", 0, false
	}
	pkg := strings.ToLower(strings.TrimSpace(m[1]))
	if pkg == "" || pkg == "version" || pkg == "go" {
		return "", 0, false
	}
	maj, err := strconv.Atoi(m[2])
	if err != nil {
		return "", 0, false
	}
	return pkg, maj, true
}

func isCIFile(path string) bool {
	lp := strings.ToLower(path)
	base := strings.ToLower(filepath.Base(path))
	return strings.HasPrefix(lp, ".github/workflows/") ||
		strings.HasPrefix(lp, ".circleci/") ||
		strings.HasPrefix(lp, ".buildkite/") ||
		strings.HasPrefix(lp, "ci/") ||
		base == ".gitlab-ci.yml" ||
		base == "jenkinsfile" ||
		base == "azure-pipelines.yml" ||
		base == "bitbucket-pipelines.yml"
}

func checkR06(f FileDiff) (Finding, bool) {
	if !isCIFile(f.Path) {
		return Finding{}, false
	}
	return Finding{
		RuleID:   RuleR06,
		Severity: "warning",
		Points:   25,
		Category: "ci",
		File:     f.Path,
		Line:     firstLineOf(f),
		Message:  "CI/CD workflow or build pipeline configuration modified",
	}, true
}

func isTestFile(path string) bool {
	lp := strings.ToLower(path)
	base := strings.ToLower(filepath.Base(path))
	if strings.HasSuffix(base, "_test.go") ||
		strings.Contains(base, ".test.") ||
		strings.Contains(base, ".spec.") ||
		strings.HasPrefix(base, "test_") ||
		strings.HasSuffix(base, "_test.py") ||
		strings.HasSuffix(base, "_spec.rb") {
		return true
	}
	parts := strings.Split(lp, "/")
	for _, p := range parts {
		if p == "test" || p == "tests" || p == "__tests__" || p == "testdata" || p == "fixtures" {
			return true
		}
	}
	return false
}

func isDocFile(path string) bool {
	lp := strings.ToLower(path)
	base := strings.ToLower(filepath.Base(path))
	return strings.HasSuffix(lp, ".md") ||
		strings.HasSuffix(lp, ".txt") ||
		strings.HasSuffix(lp, ".rst") ||
		base == "license" ||
		strings.HasPrefix(lp, "docs/")
}

func isProductionCodeFile(path string) bool {
	if isTestFile(path) || isDocFile(path) || isCIFile(path) || isAPISpecFile(path) || isDependencyFile(path) {
		return false
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".go", ".py", ".ts", ".tsx", ".js", ".jsx", ".rs", ".java", ".kt", ".cs", ".rb", ".php", ".scala", ".ex", ".exs":
		return true
	default:
		return false
	}
}

func computePrimaryRisk(findings []Finding) (int, *Finding) {
	seen := make(map[string]bool)
	score := 0
	var anchor *Finding
	for i := range findings {
		f := &findings[i]
		if !seen[f.RuleID] {
			seen[f.RuleID] = true
			score += f.Points
		}
		if (f.RuleID == RuleR01 || f.RuleID == RuleR03 || f.RuleID == RuleR04) && anchor == nil {
			anchor = f
		}
	}
	return score, anchor
}

func sortFindings(findings []Finding) {
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].RuleID != findings[j].RuleID {
			return findings[i].RuleID < findings[j].RuleID
		}
		if findings[i].File != findings[j].File {
			return findings[i].File < findings[j].File
		}
		if findings[i].Line != findings[j].Line {
			return findings[i].Line < findings[j].Line
		}
		return findings[i].Message < findings[j].Message
	})
}

func scoreAndClassify(findings []Finding) (int, RiskLevel) {
	seen := make(map[string]bool)
	score := 0
	hasR01 := false
	for _, f := range findings {
		if f.RuleID == RuleR01 {
			hasR01 = true
		}
		if !seen[f.RuleID] {
			seen[f.RuleID] = true
			score += f.Points
		}
	}
	if score > 100 {
		score = 100
	}
	switch {
	case hasR01 || score >= 85:
		return score, LevelCritical
	case score >= 50:
		return score, LevelHigh
	case score >= 15:
		return score, LevelMedium
	default:
		return score, LevelLow
	}
}

func buildRollbackPlan(level RiskLevel, findings []Finding) RollbackPlan {
	ruleSet := make(map[string]bool, len(findings))
	for _, f := range findings {
		ruleSet[f.RuleID] = true
	}

	strategy := "revert"
	window := 15
	owner := "Service On-Call Engineer"

	switch {
	case ruleSet[RuleR01]:
		strategy = "expand-contract / inverse-migration"
		window = 30
		owner = "Database Administrator & Tech Lead"
	case ruleSet[RuleR03] || ruleSet[RuleR09]:
		strategy = "flag-off / revert"
		window = 10
		owner = "Security & Service On-Call Engineer"
	case ruleSet[RuleR04]:
		strategy = "api-version-pin / revert"
		window = 15
		owner = "API Owner & Tech Lead"
	case ruleSet[RuleR02]:
		strategy = "config-restore / revert"
		window = 15
		owner = "Platform / Infrastructure Engineer"
	}

	var steps []string
	if ruleSet[RuleR03] || ruleSet[RuleR09] {
		steps = append(steps, "Disable the associated feature flag or runtime toggle immediately to stop traffic to the new code path.")
	}
	if ruleSet[RuleR01] {
		steps = append(steps, "Pause write traffic or background workers touching the affected database tables.")
		steps = append(steps, "Apply the validated inverse SQL migration or restore from the pre-deployment point-in-time snapshot using an expand/contract pattern.")
	}
	if ruleSet[RuleR04] {
		steps = append(steps, "Route API gateway or consumers back to the previous contract version and redeploy the prior service artifact.")
	}
	if ruleSet[RuleR02] {
		steps = append(steps, "Re-apply the last known-good infrastructure state or configuration manifest from version control.")
	}
	if ruleSet[RuleR05] {
		steps = append(steps, "Restore the previous dependency lockfile and redeploy the pinned build artifact.")
	}
	if ruleSet[RuleR06] {
		steps = append(steps, "Revert the CI/CD pipeline workflow file to the previous commit on the default branch.")
	}
	steps = append(steps, "Execute `git revert -m 1 <merge-commit-sha>` and deploy the rollback release through the standard pipeline.")

	verification := []string{
		"Confirm error rate, latency p95, and saturation metrics return to pre-release baseline.",
		"Run automated smoke tests against health and critical business endpoints.",
	}
	if level == LevelHigh || level == LevelCritical {
		verification = append(verification, "Verify audit logs, authentication flows, and database schema consistency after rollback.")
	}

	return RollbackPlan{
		Strategy:      strategy,
		WindowMinutes: window,
		OwnerRole:     owner,
		Steps:         steps,
		Verification:  verification,
	}
}

// FormatJSON renders the [Report] as deterministic, indented JSON.
func FormatJSON(report *Report) (string, error) {
	if report == nil {
		return "", ErrUsage
	}
	if report.Findings == nil {
		report.Findings = []Finding{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// FormatMarkdown renders the [Report] as deterministic Markdown.
func FormatMarkdown(report *Report) (string, error) {
	if report == nil {
		return "", ErrUsage
	}
	var b strings.Builder
	b.WriteString("# PR Risk & Rollback Report\n\n")
	b.WriteString(fmt.Sprintf("- **Risk Level:** `%s`\n", report.Level))
	b.WriteString(fmt.Sprintf("- **Score:** `%d/100`\n", report.Score))
	b.WriteString(fmt.Sprintf("- **Summary:** %s\n\n", report.Summary))

	b.WriteString("## Risk Factors (Findings)\n\n")
	if len(report.Findings) == 0 {
		b.WriteString("No risk findings detected.\n\n")
	} else {
		for _, f := range report.Findings {
			b.WriteString(fmt.Sprintf("- `%s:%d: %s` (%s, +%d pts) %s\n", f.File, f.Line, f.RuleID, f.Severity, f.Points, f.Message))
		}
		b.WriteString("\n")
	}

	b.WriteString("## Rollback Plan\n\n")
	b.WriteString(fmt.Sprintf("- **Strategy:** `%s`\n", report.RollbackPlan.Strategy))
	b.WriteString(fmt.Sprintf("- **Target Window:** `%d minutes`\n", report.RollbackPlan.WindowMinutes))
	b.WriteString(fmt.Sprintf("- **Owner Role:** %s\n\n", report.RollbackPlan.OwnerRole))

	b.WriteString("### Steps\n\n")
	for i, step := range report.RollbackPlan.Steps {
		b.WriteString(fmt.Sprintf("%d. %s\n", i+1, step))
	}
	b.WriteString("\n### Verification\n\n")
	for _, v := range report.RollbackPlan.Verification {
		b.WriteString(fmt.Sprintf("- [ ] %s\n", v))
	}
	return b.String(), nil
}

// RunCLI executes the command-line interface and returns exit code 0, 1, or 2.
func RunCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	mode := "classify"
	defaultFormat := "json"
	if len(args) > 0 {
		switch args[0] {
		case "classify":
			mode = "classify"
			args = args[1:]
		case "rollback":
			mode = "rollback"
			defaultFormat = "md"
			args = args[1:]
		}
	}

	fs := flag.NewFlagSet("pr-risk-rollback", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	diffPath := fs.String("diff", "", "path to unified diff file or '-' for stdin")
	format := fs.String("format", defaultFormat, "output format: json or md")
	failOn := fs.String("fail-on", "", "minimum risk level to exit 1: low, medium, high, or critical")

	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, "usage error: %v\n", err)
		return 2
	}

	if *diffPath == "" && fs.NArg() > 0 {
		*diffPath = fs.Arg(0)
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "usage error: unexpected positional arguments")
		return 2
	}

	fmtLower := strings.ToLower(strings.TrimSpace(*format))
	if fmtLower != "json" && fmtLower != "md" {
		fmt.Fprintf(stderr, "usage error: unsupported --format %q (want json or md)\n", *format)
		return 2
	}

	var failThreshold RiskLevel
	hasFailOn := false
	if strings.TrimSpace(*failOn) != "" {
		lvl, err := ParseRiskLevel(*failOn)
		if err != nil {
			fmt.Fprintf(stderr, "usage error: %v\n", err)
			return 2
		}
		failThreshold = lvl
		hasFailOn = true
	}

	rawDiff, err := readDiffInput(*diffPath, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "usage error: %v\n", err)
		return 2
	}

	report, err := Analyze(rawDiff, Options{})
	if err != nil {
		fmt.Fprintf(stderr, "usage error: %v\n", err)
		return 2
	}

	var out string
	if fmtLower == "json" {
		out, err = FormatJSON(report)
	} else {
		out, err = FormatMarkdown(report)
	}
	if err != nil {
		fmt.Fprintf(stderr, "error formatting output: %v\n", err)
		return 2
	}
	_, _ = io.WriteString(stdout, out)

	if mode == "rollback" && !hasFailOn && len(report.Findings) == 0 {
		return 0
	}
	if hasFailOn {
		if report.Level.Rank() >= failThreshold.Rank() && len(report.Findings) > 0 {
			return 1
		}
		return 0
	}
	if len(report.Findings) > 0 {
		return 1
	}
	return 0
}

func readDiffInput(diffPath string, stdin io.Reader) (string, error) {
	if diffPath == "" || diffPath == "-" {
		if stdin == nil {
			return "", ErrEmptyDiff
		}
		data, err := io.ReadAll(io.LimitReader(stdin, MaxDiffBytes+1))
		if err != nil {
			return "", err
		}
		if len(data) > MaxDiffBytes {
			return "", ErrDiffTooLarge
		}
		return string(data), nil
	}
	data, err := os.ReadFile(diffPath)
	if err != nil {
		return "", err
	}
	if len(data) > MaxDiffBytes {
		return "", ErrDiffTooLarge
	}
	return string(data), nil
}
