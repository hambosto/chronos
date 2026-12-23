// Package converter is the payload/failure conversion port
// (section 17.1/18a.3): values cross the wire as JSON payloads
// with metadata; implementations live here so client and worker
// share one conversion contract. External storage (M13b.5) and
// codecs (M13b.10) extend this port without changing callers.
package converter
