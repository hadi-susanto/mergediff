package conflicts

import (
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/session"
)

func TestChildUnknownKey(t *testing.T) {
	var p session.Parent = &ResolveSession{}
	if s, err := p.Child(session.KeyEntry + "a"); err == nil || s != nil || !strings.Contains(err.Error(), session.KeyEntry+"a") {
		t.Errorf("Child(entry key) = %v, %v; want an error naming the key", s, err)
	}
}
