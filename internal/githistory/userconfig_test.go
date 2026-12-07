package githistory

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestUserLogConfig: settings in the user's config that change git log's
// output (log.showSignature, log.follow) do not reach the commands this
// package parses.
func TestUserLogConfig(t *testing.T) {
	r, h := open(t)
	h.Git("config", "log.showSignature", "true")
	h.Git("config", "log.follow", "true")
	if _, err := exec.LookPath("ssh-keygen"); err == nil {
		key := filepath.Join(t.TempDir(), "key")
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen: %v\n%s", err, out)
		}
		h.Git("config", "gpg.format", "ssh")
		h.Git("config", "user.signingkey", key)
		h.Git("-c", "commit.gpgsign=true", "commit", "-q", "-S", "--allow-empty", "-m", "Signed")
	}

	c, err := r.Resolve("HEAD")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	msg, err := r.Message(c.Hash)
	if err != nil || msg != c.Subject {
		t.Errorf("Message = %q, %v; want %q", msg, err, c.Subject)
	}
	rg, err := r.ParseRange("HEAD~2...HEAD")
	if err != nil {
		t.Fatalf("ParseRange: %v", err)
	}
	if _, err := r.Commits(rg, nil, 0, 10); err != nil {
		t.Errorf("Commits: %v", err)
	}

	// log.follow: git log follows a single path through renames, rev-list
	// --count does not; both must count the same commits.
	whole, err := r.ParseRange("")
	if err != nil {
		t.Fatal(err)
	}
	cs, err := r.Commits(whole, []string{"src/Checkout.java"}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.Count(context.Background(), whole, []string{"src/Checkout.java"})
	if err != nil || n != len(cs) {
		t.Errorf("Count = %d, %v; Commits listed %d", n, err, len(cs))
	}
}

// TestShortHashIsGits: short hashes are Git's own abbreviation (core.abbrev,
// longer where 7 digits are ambiguous), so a copied "<short>:<path>" names
// one object.
func TestShortHashIsGits(t *testing.T) {
	r, h := open(t)
	h.Git("config", "core.abbrev", "12")
	c, err := r.Resolve(h.Commit["merge"])
	if err != nil {
		t.Fatal(err)
	}
	if c.Short != c.Hash[:12] {
		t.Errorf("Short = %q, want %q", c.Short, c.Hash[:12])
	}
	if len(c.ParentShorts) != 2 || c.ParentShorts[0] != c.Parents[0][:12] || c.ParentShorts[1] != c.Parents[1][:12] {
		t.Errorf("ParentShorts = %q, parents %q", c.ParentShorts, c.Parents)
	}
	rg, err := r.ParseRange("")
	if err != nil {
		t.Fatal(err)
	}
	cs, err := r.Commits(rg, nil, 0, 1)
	if err != nil || len(cs) != 1 || len(cs[0].Short) != 12 {
		t.Errorf("Commits = %+v, %v", cs, err)
	}
}
