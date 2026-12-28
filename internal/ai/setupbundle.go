package ai

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// setupBundleMarker is in the header of the pin that ai-capabilities'
// setup.sh --bundle writes ("# Written by ai-general-capabilities setup.sh
// --bundle. ...", setup/bundle.sh). Hub provisioning and the ai-capabilities
// skillset-update bot install and update a bundle that way. Its pin has its
// own schema (tier, provided_files, managed_mcp_servers, ...) that keyto ai
// does not read, so keyto ai must not rewrite it (#53).
const setupBundleMarker = "setup.sh --bundle"

// SetupBundleHowTo says how a setup.sh --bundle install is updated.
const SetupBundleHowTo = "Update it the way it was installed: with ai-capabilities' skillset-update bot,\n" +
	"or by running `bash setup.sh --bundle ... --yes` from a hemfrid/ai-capabilities\n" +
	"checkout with --dest set to this repo, --source-sha set to that checkout's commit,\n" +
	"and the tier, stack and tracker in " + PinPath + "\n" +
	"(all flags: docs/bundles-and-tiers.md in ai-capabilities)."

// ErrManagedBySetup refuses to change a repo whose bundle setup.sh --bundle
// installed.
var ErrManagedBySetup = errors.New("this repo's AI bundle is managed by ai-capabilities' setup.sh --bundle, not by keyto ai;\n" +
	"nothing was changed. " + SetupBundleHowTo)

// PinManagedBySetup reports whether the repo's pin was written by setup.sh
// --bundle: the marker is in the comment lines above its first key. It reads
// the header only, so it answers for a pin keyto ai cannot parse too. No pin
// is false.
func PinManagedBySetup(repoRoot string) (bool, error) {
	data, err := os.ReadFile(filepath.Join(repoRoot, PinPath))
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("ai: read pin: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "#") {
			return false, nil
		}
		if strings.Contains(line, setupBundleMarker) {
			return true, nil
		}
	}
	return false, nil
}

// refuseSetupBundle returns ErrManagedBySetup for a setup.sh --bundle repo.
func refuseSetupBundle(root string) error {
	managed, err := PinManagedBySetup(root)
	if err != nil {
		return err
	}
	if managed {
		return ErrManagedBySetup
	}
	return nil
}
