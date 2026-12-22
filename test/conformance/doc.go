// Package conformance is the real-server/PostgreSQL conformance harness
// (section 15 item 8): one scenario per parity row, named
// TestConformance_<ID>_..., run against a booted server and PostgreSQL
// through this harness. docs/PARITY.md is generated from its results
// (scripts/generate_parity.py); tests are discovered by name, never
// hand-edited into the parity file.
package conformance
