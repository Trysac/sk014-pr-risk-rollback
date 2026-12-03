// Package prriskrollback classifies pull request unified diffs by operational
// risk (SQL migrations, infrastructure/configuration, authentication/RBAC,
// public API contracts, major dependency bumps, CI workflows, diff size,
// missing tests, and missing feature flags) and generates deterministic
// rollback plans in JSON and Markdown.
package prriskrollback
