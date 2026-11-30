package eve

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The EVE launcher no longer lets players pick a settings profile: the client always
// reads and writes settings_Default. Other settings_* folders therefore only serve as
// storage that Lost UI saves to and imports (loads) from.

var profileNameRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// DefaultProfile is the profile folder the EVE client uses.
const DefaultProfile = "settings_Default"

// CreateProfile creates an empty profile folder settings_<name> on a server.
func (s Store) CreateProfile(server, name string) (Profile, error) {
	if !profileNameRe.MatchString(name) {
		return Profile{}, errors.New("use 1-40 letters, digits, - or _ for the name")
	}
	p := Profile{Store: s, Server: server, Name: "settings_" + name}
	existing, err := s.Profiles(server)
	if err != nil {
		return Profile{}, err
	}
	for _, e := range existing {
		if strings.EqualFold(e, p.Name) { // Windows folder names ignore case
			return Profile{}, fmt.Errorf("%s already exists", e)
		}
	}
	if err := os.Mkdir(p.Dir(), 0o755); err != nil {
		return Profile{}, err
	}
	return p, nil
}

// SaveTo copies files of this profile into another profile of the same server.
// Files that would be overwritten there are backed up in that profile first.
func (p Profile) SaveTo(dst Profile, files []File) error {
	if dst.Server != p.Server || dst.Name == p.Name {
		return errors.New("choose another profile of the same server")
	}
	var names []string
	for _, f := range files {
		names = append(names, fileName(f.Kind, f.ID))
	}
	if err := dst.backupExisting("save", names); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	for _, n := range names {
		if err := copyFile(filepath.Join(p.Dir(), n), filepath.Join(dst.Dir(), n)); err != nil {
			return err
		}
	}
	return nil
}

// backupExisting backs up those of the named files that exist; it creates no backup
// when none of them exists.
func (p Profile) backupExisting(prefix string, names []string) error {
	var existing []string
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(p.Dir(), n)); err == nil {
			existing = append(existing, n)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if len(existing) == 0 {
		return nil
	}
	return p.backup(prefix, existing)
}
