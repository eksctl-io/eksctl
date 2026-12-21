package builder_test

import (
	"os/exec"
	"testing"
)

// TestBetaLambda runs the Python unit tests for templates/beta.py. It is skipped when
// python3 is not installed.
func TestBetaLambda(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not found, so skipping beta.py unit tests")
	}
	// -I isolates the tests from the caller's environment. -B skips writing bytecode.
	cmd := exec.Command(python, "-I", "-B", "templates/beta_test.py", "-v")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("beta.py unit tests failed: %v\n%s", err, output)
	}
}
