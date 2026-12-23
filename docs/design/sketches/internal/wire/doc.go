// Package wire is the SDK's wire-conversion home (section 17.1):
// the only SDK-internal package importing the generated api
// module besides the proxy leaf. It owns Connect client
// construction and RPC translation into plain values so public
// sdk/client signatures never name generated types (section
// 9.7/section 17.2). Error values cross as *wire.Error carrying
// the connect code and message; sdk/client maps them to SDK
// sentinels/types.
package wire
