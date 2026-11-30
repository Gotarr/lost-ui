package eve

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Link ties an account to its characters. The JSON layout matches lostui.conf
// written by the old Electron version, so existing links keep working.
type Link struct {
	AccID   string   `json:"accId"`
	CharIDs []string `json:"charIds"`
}

// Links reads the account links stored in <base>/lostui.conf.
func (s Store) Links() ([]Link, error) {
	data, err := os.ReadFile(filepath.Join(s.Base, linkFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var links []Link
	if err := json.Unmarshal(data, &links); err != nil {
		return nil, err
	}
	return links, nil
}

// SetLink stores the characters of an account; an empty list removes the link.
func (s Store) SetLink(accID string, charIDs []string) error {
	links, err := s.Links()
	if err != nil {
		return err
	}
	// Keep the position of an existing link so edited accounts do not jump in the list.
	out := make([]Link, 0, len(links)+1)
	found := false
	for _, l := range links {
		if l.AccID != accID {
			out = append(out, l)
			continue
		}
		found = true
		if len(charIDs) > 0 {
			out = append(out, Link{AccID: accID, CharIDs: charIDs})
		}
	}
	if !found && len(charIDs) > 0 {
		out = append(out, Link{AccID: accID, CharIDs: charIDs})
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.Base, linkFile), data, 0o644)
}
