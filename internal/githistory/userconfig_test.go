package githistory

import (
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
	n, err := r.Count(whole, []string{"src/Checkout.java"})
	if err != nil || n != len(cs) {
		t.Errorf("Count = %d, %v; Commits listed %d", n, err, len(cs))
	}
}
