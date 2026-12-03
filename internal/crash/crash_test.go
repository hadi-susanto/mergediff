package crash

import (
	"strings"
	"sync"
	"testing"
)

func TestGoReportsPanics(t *testing.T) {
	var got any
	var stack string
	var wg sync.WaitGroup
	wg.Add(1)
	SetHandler(func(value any, st []byte) {
		got, stack = value, string(st)
		wg.Done()
	})
	defer SetHandler(nil)
	Go(func() { panic("boom") })
	wg.Wait()
	if got != "boom" {
		t.Errorf("value = %v, want boom", got)
	}
	if !strings.Contains(stack, "crash_test.go") {
		t.Errorf("stack does not show where it panicked:\n%s", stack)
	}
}

func TestGuardWithoutHandlerPanicsAgain(t *testing.T) {
	SetHandler(nil)
	defer func() {
		if r := recover(); r != "again" {
			t.Errorf("recovered %v, want the panic to go on", r)
		}
	}()
	func() {
		defer Guard()
		panic("again")
	}()
}

func TestGuardWithoutPanic(t *testing.T) {
	called := false
	SetHandler(func(any, []byte) { called = true })
	defer SetHandler(nil)
	func() {
		defer Guard()
	}()
	if called {
		t.Error("the handler ran without a panic")
	}
}
