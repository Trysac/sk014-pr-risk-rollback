# Deterministic Unified Diff Risk Classifier and Rollback Planner

Status: accepted (generated, pending human review)

## Context

Generic pull request reviews rarely quantify blast radius or require a concrete rollback procedure for high-risk changes such as destructive SQL migrations, infrastructure edits, authentication changes, or breaking public API updates.

## Decision

Implement a zero-dependency, offline unified diff parser and rule engine in Go (`prriskrollback`) covering rules SK014-R01 through SK014-R09 with capped point scoring, deterministic JSON and Markdown formatters, and standalone POSIX sh/awk scripts for the Lite and Pro skill packages.

## Consequences

Pull requests can be gated deterministically in CI or local agent workflows with reproducible risk levels, zero network/environment side effects, and tailored rollback steps.
