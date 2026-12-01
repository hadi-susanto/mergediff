package gui

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/session"
)

// TestSaveSideServes: diff and scratch windows serve SaveSide; any other
// window gets errWrongMode naming the call.
func TestSaveSideServes(t *testing.T) {
	if _, err := as[sideSaver](newWindowState(session.NewScratch()), "SaveSide"); err != nil {
		t.Errorf("scratch: %v", err)
	}
	if _, err := as[sideSaver](newWindowState(&session.DiffSession{}), "SaveSide"); err != nil {
		t.Errorf("diff: %v", err)
	}
	_, err := as[sideSaver](newWindowState(diffSession()), "SaveSide")
	if !errors.Is(err, errWrongMode) || !strings.HasPrefix(err.Error(), "SaveSide: ") {
		t.Errorf("a window without SaveSide = %v, want errWrongMode naming it", err)
	}
}

func TestMarshalError(t *testing.T) {
	code := func(err error) string {
		data := marshalError(err)
		if data == nil {
			return ""
		}
		var v struct{ Code string }
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatalf("invalid JSON %q: %v", data, err)
		}
		return v.Code
	}
	scratchErr := session.NewScratch().SaveSide(session.SideLeft, "x", false)
	for err, want := range map[error]string{
		scratchErr: codeNotSaveable,
		fmt.Errorf("a.txt %w", session.ErrChangedOnDisk): codeChangedOnDisk,
		errors.New("permission denied"):                  "",
	} {
		if got := code(err); got != want {
			t.Errorf("code(%v) = %q, want %q", err, got, want)
		}
	}
}
