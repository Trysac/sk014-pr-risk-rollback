// Package prriskrollback is a small, dependency-free Go library: Classify a pull request by risk from its diff (migrations, config, auth, public API, dependencies) and write a rollback plan. Use before merging or releasing, or when asked about blast radius
//
// The public API is every exported identifier of this root package. Functions are pure: they do
// no I/O, keep no global mutable state and report invalid input through returned errors.
package prriskrollback
