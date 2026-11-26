package sendwell

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestRebrandLeavesNothing fails when visible text still says Warmbly, which is
// what an upstream merge brings in until scripts/sendwell/rebrand.sh is re-run.
func TestRebrandLeavesNothing(t *testing.T) {
	for _, tool := range []string{"perl", "git", "sh"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	root := repoRoot(t)
	cmd := exec.Command("sh", filepath.Join(root, "scripts/sendwell/rebrand.sh"), "--check")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("rebrand check failed: %v\n%s", err, out)
	}
}
