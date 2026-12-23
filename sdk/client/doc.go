// Package client is the public Chronos client (section 17.1):
// lazy Connect client construction, workflow start/describe/
// history, and typed errors. It imports generated api types only
// at the transport edge; the public surface speaks Chronos values
// (section 9.7 wire-leakage rule).
package client
