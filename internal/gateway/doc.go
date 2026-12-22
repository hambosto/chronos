// Package gateway is the transport layer only (section 17.1): it decodes
// and validates Connect RPCs and the Gin non-RPC HTTP surface, authenticates
// and authorizes through consumer-declared ports, translates to domain
// calls, and encodes responses. It owns no state transitions and no SQL.
package gateway
