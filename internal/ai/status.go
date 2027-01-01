package ai

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
)

type Status struct {
	InstalledTag string
	LatestTag    string
	UpToDate     bool
	Modified     []string // bundle files locally edited since install
	Missing      []string // bundle files locally deleted since install
	// ManagedBySetup: ai-capabilities' setup.sh --bundle installed the
	// bundle, so keyto ai does not update it; the other fields are empty.
	ManagedBySetup bool
}

// GetStatus compares the pin against the latest release tag and against the
// working tree (post-substitution baseline hashes).
func GetStatus(ctx context.Context, root string, d Deps) (*Status, error) {
	managed, err := PinManagedBySetup(root)
	if err != nil {
		return nil, err
	}
	if managed {
		return &Status{ManagedBySetup: true}, nil
	}
	pin, err := LoadPin(root)
	if err != nil {
		return nil, err
	}
	if pin == nil {
		return nil, errors.New("no bundle installed here — run 'keyto ai init'")
	}
	meta, err := fetchMeta(ctx, d)
	if err != nil {
		return nil, err
	}

	st := &Status{
		InstalledTag: DisplayTag(pin.Tag),
		LatestTag:    meta.Tag,
		UpToDate:     pin.Tag == meta.Tag,
	}
	for _, f := range pin.Files {
		cur, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.Path)))
		switch {
		case readErr != nil && os.IsNotExist(readErr):
			st.Missing = append(st.Missing, f.Path)
		case readErr != nil:
			return nil, readErr
		case sha256Hex(cur) != f.SHA256:
			st.Modified = append(st.Modified, f.Path)
		}
	}
	sort.Strings(st.Modified)
	sort.Strings(st.Missing)
	return st, nil
}
