package anvil

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Tested is the Foundry major version Smithy is tested with. Older Anvils lack flags and RPC
// methods Smithy uses (--no-rate-limit, anvil_mine with an interval, the prestate tracer).
const Tested = 1

// Version runs `bin --version` and returns its version, e.g. "1.5.1-stable".
func Version(ctx context.Context, bin string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--version")
	Quiet(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("run %s --version (is Foundry installed? https://getfoundry.sh): %w", bin, err)
	}
	v := ParseVersion(string(out))
	if v == "" {
		return "", fmt.Errorf("%s --version printed %q, which does not look like Anvil", bin, firstLine(string(out)))
	}
	return v, nil
}

var versionRe = regexp.MustCompile(`(?i)anvil\s+(?:version:?\s*)?v?(\d+\.\d+\.\d+[^\s]*)`)

// ParseVersion reads the version out of `anvil --version`, in the current form
// ("anvil Version: 1.5.1-stable") and the older one ("anvil 0.2.0 (abc123 2024-01-01)").
func ParseVersion(out string) string {
	m := versionRe.FindStringSubmatch(out)
	if m == nil {
		return ""
	}
	return m[1]
}

// Outdated says whether version is older than the Foundry major version Smithy is tested with.
func Outdated(version string) bool {
	major, err := strconv.Atoi(strings.SplitN(version, ".", 2)[0])
	return err == nil && major < Tested
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}
