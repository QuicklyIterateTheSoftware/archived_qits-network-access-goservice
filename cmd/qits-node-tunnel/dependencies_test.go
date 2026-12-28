package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Go writes the version of every module a binary uses into the binary. A qits library is bumped
// several times a day, so using one gives a new qits-node-tunnel with each bump: every node then
// installs it and restarts its tunnel, which cuts the connections that run through it (qits-5593).
func TestTheTunnelUsesNoOtherQitsModule(t *testing.T) {
	const own = "qits.wohlben.eu/qits-network-access-goservice"
	cmd := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{.Path}} {{$.ImportPath}}{{end}}", ".")
	cmd.Env = append(os.Environ(), "GOOS=linux", "CGO_ENABLED=0")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	sawOwn := false
	for line := range strings.Lines(string(out)) {
		module, pkg, _ := strings.Cut(strings.TrimSpace(line), " ")
		if module == own {
			sawOwn = true
		} else if strings.HasPrefix(module, "qits.wohlben.eu/") {
			t.Errorf("qits-node-tunnel uses %s: each bump of %s would restart the tunnel of every node and cut its connections. Copy the small part it needs into internal/client/ (qits-5593).", pkg, module)
		}
	}
	if !sawOwn {
		t.Fatalf("go list does not name the module itself:\n%s", out)
	}
}
