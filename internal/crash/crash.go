// Package crash carries panics in background goroutines to the crash
// report. main's deferred recover only covers the main goroutine, and
// Wails' PanicHandler only bound methods: a panic anywhere else would end
// the process without the crash log. Work started with Go, or guarded
// with a deferred Guard, reports through the handler main installs, which
// writes the report and exits. Without a handler (tests) the panic goes on
// as usual.
package crash

import (
	"runtime/debug"
	"sync/atomic"
)

// Handler reports a panic value and its stack, then ends the process.
type Handler func(value any, stack []byte)

var handler atomic.Pointer[Handler]

// SetHandler installs h for every later panic; nil removes it.
func SetHandler(h Handler) {
	if h == nil {
		handler.Store(nil)
		return
	}
	handler.Store(&h)
}

// Guard, deferred first thing in a goroutine, passes a panic to the
// handler. It never lets the goroutine carry on as if nothing happened:
// without a handler it panics again.
func Guard() {
	r := recover()
	if r == nil {
		return
	}
	h := handler.Load()
	if h == nil {
		panic(r)
	}
	(*h)(r, debug.Stack())
}

// Go runs f in a new goroutine guarded by Guard.
func Go(f func()) {
	go func() {
		defer Guard()
		f()
	}()
}
