package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const LockfileName = "skillhub.lock.json"

type Lockfile struct {
	Version int                       `json:"version"`
	Updated time.Time                 `json:"updated"`
	Skills  map[string]InstalledSkill `json:"skills"`
}

type InstalledSkill struct {
	Name              string    `json:"name"`
	Label             string    `json:"label"`
	Slug              string    `json:"slug"`
	Version           string    `json:"version"`
	Mode              string    `json:"mode"`
	Tags              []string  `json:"tags"`
	PackageURL        string    `json:"package_url"`
	UpdateManifestURL string    `json:"update_manifest_url"`
	InstallDir        string    `json:"install_dir"`
	InstalledAt       time.Time `json:"installed_at"`
}

func LoadLockfile(root string) (Lockfile, error) {
	path := filepath.Join(root, LockfileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Lockfile{Version: 1, Updated: time.Now().UTC(), Skills: map[string]InstalledSkill{}}, nil
		}
		return Lockfile{}, err
	}
	var lockfile Lockfile
	if err := json.Unmarshal(data, &lockfile); err != nil {
		return Lockfile{}, err
	}
	if lockfile.Skills == nil {
		lockfile.Skills = map[string]InstalledSkill{}
	}
	if lockfile.Version == 0 {
		lockfile.Version = 1
	}
	return lockfile, nil
}

func SaveLockfile(root string, lockfile Lockfile) error {
	lockfile.Version = 1
	lockfile.Updated = time.Now().UTC()
	if lockfile.Skills == nil {
		lockfile.Skills = map[string]InstalledSkill{}
	}
	data, err := json.MarshalIndent(lockfile, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(root, LockfileName)
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
