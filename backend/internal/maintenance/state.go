// Package maintenance persists scoped maintenance policy outside the application database.
package maintenance

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/google/uuid"
)

const (
	Directory    = "/var/lib/wuzz-maintenance"
	PolicyFile   = "feature.json"
	FullFlag     = "enabled"
	ModeNormal   = "normal"
	ModeFeature  = "feature"
	ModeFull     = "full"
	CloseCode    = 1013
	ResponseCode = "MAINTENANCE_MODE"
	MaxAccounts  = 50
	maxFile      = 8192
)

type FeaturePolicy struct {
	Active        bool              `json:"active"`
	AccountIDs    []string          `json:"account_ids"`
	AccountLabels map[string]string `json:"account_labels,omitempty"`
}

var usernamePattern = regexp.MustCompile("^[A-Za-z0-9_.-]{1,40}$")

func AccountLabels(ids []string, labels map[string]string) map[string]string {
	filtered := make(map[string]string)
	for _, id := range ids {
		if label := labels[id]; usernamePattern.MatchString(label) {
			filtered[id] = label
		}
	}
	return filtered
}

func NormalizeAccounts(ids []string) ([]string, error) {
	if len(ids) > MaxAccounts {
		return nil, fmt.Errorf("maksimal %d akun penguji", MaxAccounts)
	}
	normalized := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		account, err := uuid.Parse(id)
		if err != nil || account == uuid.Nil {
			return nil, errors.New("ID akun penguji tidak valid")
		}
		canonical := account.String()
		if !seen[canonical] {
			normalized = append(normalized, canonical)
			seen[canonical] = true
		}
	}
	return normalized, nil
}

func ReadPolicy(dir string) (FeaturePolicy, error) {
	file, err := os.Open(filepath.Join(dir, PolicyFile))
	if err != nil {
		return FeaturePolicy{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFile+1))
	if err != nil {
		return FeaturePolicy{}, err
	}
	if len(data) > maxFile {
		return FeaturePolicy{}, errors.New("maintenance policy too large")
	}
	var policy *FeaturePolicy
	if err := json.Unmarshal(data, &policy); err != nil {
		return FeaturePolicy{}, err
	}
	if policy == nil || policy.Active && len(policy.AccountIDs) == 0 {
		return FeaturePolicy{}, errors.New("incomplete maintenance policy")
	}
	policy.AccountIDs, err = NormalizeAccounts(policy.AccountIDs)
	policy.AccountLabels = AccountLabels(policy.AccountIDs, policy.AccountLabels)
	return *policy, err
}

// WritePolicy uses an atomic rename so an active reader never sees a partial allowlist.
func WritePolicy(dir string, policy FeaturePolicy) error {
	ids, err := NormalizeAccounts(policy.AccountIDs)
	if err != nil {
		return err
	}
	if policy.Active && len(ids) == 0 {
		return errors.New("tambahkan minimal satu akun penguji")
	}
	policy.AccountIDs = ids
	policy.AccountLabels = AccountLabels(ids, policy.AccountLabels)
	file, err := os.CreateTemp(dir, ".feature-")
	if err != nil {
		return err
	}
	defer func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}()
	// The app container runs as a different UID with a read-only mount.
	if err := file.Chmod(0644); err != nil {
		return err
	}
	if err := json.NewEncoder(file).Encode(policy); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, PolicyFile))
}

type Gate struct{ Dir string }

func (g Gate) Mode() string {
	mode, _ := g.state()
	return mode
}

func (g Gate) Allows(userID string) bool {
	mode, policy := g.state()
	switch mode {
	case ModeNormal:
		return true
	case ModeFeature:
		for _, id := range policy.AccountIDs {
			if id == userID {
				return true
			}
		}
	}
	return false
}

func (g Gate) Ready() bool {
	_, err := ReadPolicy(g.Dir)
	return g.Dir != "" && err == nil
}

func (g Gate) state() (string, FeaturePolicy) {
	if g.Dir == "" {
		return ModeNormal, FeaturePolicy{}
	}
	if _, err := os.Stat(filepath.Join(g.Dir, FullFlag)); !errors.Is(err, os.ErrNotExist) {
		return ModeFull, FeaturePolicy{}
	}
	policy, err := ReadPolicy(g.Dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if _, dirErr := os.Stat(g.Dir); dirErr != nil {
			return ModeFull, FeaturePolicy{}
		}
	case err != nil:
		return ModeFull, FeaturePolicy{}
	case policy.Active:
		return ModeFeature, policy
	}
	return ModeNormal, policy
}
