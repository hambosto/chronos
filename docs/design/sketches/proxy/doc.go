// Package proxy exposes the workflow-service proxy sketch (section 9.7).
//
// It is the only SDK package permitted to reference generated wire
// types; in the product module it returns the generated Connect handler
// for the WorkflowService (generated in the api module, section 17.3) as
// an http.Handler for a net/http mux. Here the forwarding boundary is a
// narrow interface so the sketch needs no generated code.
//
// Files (section 18.1): proxy.go (Client port and Options), proxy_handler.go (NewHandler) — configuration and handler mechanics never share a file.
package proxy
