package ai

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hemfrid/keyto-hub-cli/internal/hub"
)

// setupBundlePin is an excerpt of a pin that ai-capabilities' setup.sh
// --bundle writes (setup/bundle.sh): its own header and schema, no `tag`, no
// `files`. keyto-scheduler had one when `keyto ai update` rewrote it (#53).
const setupBundlePin = `# Version-pin / provenance record for the installed skills bundle.
# Written by ai-general-capabilities setup.sh --bundle. Committed (provenance, not state).
source_repo: hemfrid/ai-capabilities
source_sha: 'e9d16605f27491c7ccdc420d011c077d9a8522a5'
framework_version: '1.1.0'
manifest_commit: '6745fe57ef1ddece97e67d2f77ae920e022a2d4f'
tier: 't1'
fetched_at: '2026-07-04T04:28:47Z'
install_inputs:
  stack: 'nextjs'
  stacks: ['nextjs-hub', 'talos-helm']
  tracker: 'none'
  business_value: 'Run better'
  telemetry_endpoint: 'https://hub.keytolabs.com/api/telemetry/events'
managed_mcp_servers: ['context7', 'chrome-devtools']
repo_owned: []
agents_md_block_sha256: '16c83fcf'
provided_files:
  - path: '.claude/agents/api-designer.md'
    sha256: 'aa'
`

// setupBundleRepo is a committed repo whose bundle setup.sh --bundle installed.
func setupBundleRepo(t *testing.T) string {
	t.Helper()
	root := initTestRepo(t)
	for path, body := range map[string]string{
		PinPath:                          setupBundlePin,
		".claude/agents/api-designer.md": "# setup.sh's api designer\n",
	} {
		dst := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitCommitAll(t, root)
	return root
}

// offlineDeps fails the test if a flow reaches the Hub: a setup.sh install is
// refused before any fetch.
func offlineDeps(t *testing.T) Deps {
	return Deps{
		Meta: func(context.Context) (*hub.AIBundleMeta, error) {
			t.Error("fetched bundle meta for a setup.sh --bundle repo")
			return nil, errors.New("offline")
		},
		Tarball: func(context.Context, string) ([]byte, error) {
			t.Error("fetched the tarball for a setup.sh --bundle repo")
			return nil, errors.New("offline")
		},
	}
}

func assertUntouched(t *testing.T, root string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(root, PinPath))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != setupBundlePin {
		t.Errorf("the setup.sh pin was rewritten:\n%s", got)
	}
	clean, err := IsClean(root)
	if err != nil {
		t.Fatal(err)
	}
	if !clean {
		t.Error("the working tree changed")
	}
}

func TestPinManagedBySetup(t *testing.T) {
	cases := map[string]struct {
		pin  string
		want bool
	}{
		"setup.sh header":         {setupBundlePin, true},
		"CRLF line endings":       {strings.ReplaceAll(setupBundlePin, "\n", "\r\n"), true},
		"long comment line first": {"# " + strings.Repeat("x", 100_000) + "\n" + setupBundlePin, true},
		"keyto ai init header": {"# Version-pin / provenance record for the installed AI skills bundle.\n" +
			"# Written by `keyto ai init`; updated by `keyto ai update`. Committed.\ntag: v1.3.2\n", false},
		"mention below the header only": {"# Written by `keyto ai init`; updated by `keyto ai update`. Committed.\n" +
			"tag: v1.3.2\n# moved off setup.sh --bundle\n", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, ".keyto"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, PinPath), []byte(tc.pin), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := PinManagedBySetup(root)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("PinManagedBySetup = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPinManagedBySetup_PinThatInitWrites(t *testing.T) {
	root := t.TempDir()
	if err := SavePin(root, samplePin()); err != nil {
		t.Fatal(err)
	}
	if got, err := PinManagedBySetup(root); err != nil || got {
		t.Errorf("PinManagedBySetup = %v, %v; want false, nil", got, err)
	}
}

func TestPinManagedBySetup_NoPin(t *testing.T) {
	if got, err := PinManagedBySetup(t.TempDir()); err != nil || got {
		t.Errorf("PinManagedBySetup = %v, %v; want false, nil", got, err)
	}
}

func TestUpdateRefusesSetupBundle(t *testing.T) {
	root := setupBundleRepo(t)
	_, err := Update(context.Background(), root, offlineDeps(t))
	if !errors.Is(err, ErrManagedBySetup) {
		t.Fatalf("Update error = %v, want ErrManagedBySetup", err)
	}
	if !strings.Contains(err.Error(), "setup.sh --bundle") {
		t.Errorf("the refusal should say how to update: %q", err)
	}
	assertUntouched(t, root)
}

// The refusal comes before the clean-tree check: committing first would not help.
func TestUpdateRefusesSetupBundle_DirtyTree(t *testing.T) {
	root := setupBundleRepo(t)
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Update(context.Background(), root, offlineDeps(t)); !errors.Is(err, ErrManagedBySetup) {
		t.Fatalf("Update error = %v, want ErrManagedBySetup", err)
	}
}

func TestInitRefusesSetupBundle(t *testing.T) {
	root := setupBundleRepo(t)
	_, err := Init(context.Background(), root, offlineDeps(t))
	if !errors.Is(err, ErrManagedBySetup) {
		t.Fatalf("Init error = %v, want ErrManagedBySetup", err)
	}
	if strings.Contains(err.Error(), "run 'keyto ai update'") {
		t.Errorf("Init should not advise keyto ai update here: %q", err)
	}
	assertUntouched(t, root)
}

func TestStatusSetupBundle(t *testing.T) {
	root := setupBundleRepo(t)
	st, err := GetStatus(context.Background(), root, offlineDeps(t))
	if err != nil {
		t.Fatalf("GetStatus: %v", err)
	}
	if !st.ManagedBySetup {
		t.Errorf("status = %+v, want ManagedBySetup", st)
	}
	assertUntouched(t, root)
}
