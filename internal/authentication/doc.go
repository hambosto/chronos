// Package authentication verifies credentials (section 17.1: API keys
// today; JWT/OIDC and mTLS land at N03/N04). Ports are declared by
// consumers; this package owns API-key minting, SHA-256 hashing, and
// constant-time verification.
package authentication
