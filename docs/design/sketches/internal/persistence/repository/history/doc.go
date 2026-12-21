// Package history is the history-events repository: append-only
// event writes (dense event IDs, one transaction with state) and
// history reads. The sketch ships history.go (type + constructor)
// and history_append.go (append); history_read.go (reads) lands with
// the implementing task (section 18.1).
package history
