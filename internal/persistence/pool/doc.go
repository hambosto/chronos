// Package pool holds pool wiring and LISTEN/NOTIFY wakeups only
// (section 18.7). It opens no transactions and carries no retry
// machinery: serialization and deadlock errors surface to the caller.
package pool
