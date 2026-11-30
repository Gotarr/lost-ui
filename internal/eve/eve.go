// Package eve reads and writes EVE Online client settings files
// (core_char_<id>.dat and core_user_<id>.dat) and their backups.
package eve

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Kind is the type of a settings file.
type Kind string

const (
	Char Kind = "char" // per-character settings
	User Kind = "user" // per-account settings
)

// File is one settings file inside a profile folder.
type File struct {
	Profile string // profile folder name, e.g. "settings_Default"
	Name    string // file name, e.g. "core_char_123.dat"
	ID      string
	Kind    Kind
}

var (
	fileRe   = regexp.MustCompile(`^core_(char|user)_([0-9]+)\.dat$`)
	serverRe = regexp.MustCompile(`^[a-z].*_(tq|sisi)_`)
	backupRe = regexp.MustCompile(`^([a-z]{4})_([0-9]{8}-[0-9]{6})\.zip$`)
)

const (
	backupDir  = "backups"
	backupTime = "20060102-150405"
	linkFile   = "lostui.conf"
)

// DefaultBaseDir returns the folder holding the EVE server folders.
func DefaultBaseDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "CCP", "EVE"), nil
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "EVE Online", "p_drive",
			"Local Settings", "Application Data", "CCP", "EVE", "SharedCache", "wineenv", "drive_c",
			"users", os.Getenv("USER"), "Local Settings", "Application Data", "CCP", "EVE"), nil
	}
	return "", fmt.Errorf("unsupported platform %s", runtime.GOOS)
}

// Store gives access to the settings below a base folder.
type Store struct {
	Base string
}

// Servers lists the server folders (e.g. "c_eve_sharedcache_tq_tranquility").
func (s Store) Servers() ([]string, error) {
	return s.dirs(s.Base, func(n string) bool { return serverRe.MatchString(n) })
}

// Profiles lists the profile folders of a server (e.g. "settings_Default").
func (s Store) Profiles(server string) ([]string, error) {
	return s.dirs(filepath.Join(s.Base, server), func(n string) bool { return strings.HasPrefix(n, "settings") })
}

// DefaultLocation returns the first Tranquility server and its first profile.
func (s Store) DefaultLocation() (server, profile string, err error) {
	servers, err := s.Servers()
	if err != nil {
		return "", "", err
	}
	for _, sv := range servers {
		if !strings.Contains(sv, "_tq_") {
			continue
		}
		profiles, err := s.Profiles(sv)
		if err != nil {
			return "", "", err
		}
		if len(profiles) > 0 {
			return sv, profiles[0], nil
		}
	}
	return "", "", errors.New("no Tranquility settings folder found")
}

func (s Store) dirs(dir string, keep func(string) bool) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && keep(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// Profile is one settings folder, e.g. <base>/<server>/settings_Default.
type Profile struct {
	Store  Store
	Server string
	Name   string
}

// Dir returns the absolute folder of the profile.
func (p Profile) Dir() string { return filepath.Join(p.Store.Base, p.Server, p.Name) }

// Files lists the settings files of the profile.
func (p Profile) Files() ([]File, error) {
	return listFiles(p.Dir(), p.Name)
}

func listFiles(dir, profile string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []File
	for _, e := range entries {
		if f, ok := parseFile(e.Name(), profile); ok && !e.IsDir() {
			out = append(out, f)
		}
	}
	return out, nil
}

func parseFile(name, profile string) (File, bool) {
	m := fileRe.FindStringSubmatch(name)
	if m == nil {
		return File{}, false
	}
	return File{Profile: profile, Name: name, ID: m[2], Kind: Kind(m[1])}, true
}

func fileName(k Kind, id string) string { return fmt.Sprintf("core_%s_%s.dat", k, id) }

// Copy copies the settings of source to every target, after backing up the targets.
func (p Profile) Copy(k Kind, source string, targets []string) error {
	return p.copyAll(string(k), []copyJob{{k, source, targets}})
}

// CopyBoth copies character and account settings in one step with a single backup.
func (p Profile) CopyBoth(srcChar, srcAcc string, chars, accs []string) error {
	return p.copyAll("alls", []copyJob{{Char, srcChar, chars}, {User, srcAcc, accs}})
}

type copyJob struct {
	kind    Kind
	source  string
	targets []string
}

func (p Profile) copyAll(prefix string, jobs []copyJob) error {
	var backup []string
	for _, j := range jobs {
		for _, t := range j.targets {
			backup = append(backup, fileName(j.kind, t))
		}
	}
	if err := p.backup(prefix, backup); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	for _, j := range jobs {
		src := filepath.Join(p.Dir(), fileName(j.kind, j.source))
		for _, t := range j.targets {
			if t == j.source {
				continue
			}
			if err := copyFile(src, filepath.Join(p.Dir(), fileName(j.kind, t))); err != nil {
				return err
			}
		}
	}
	return nil
}

// backup zips the named files into backups/<prefix>_<UTC time>.zip. The prefix must be
// four lowercase letters (char, user, alls, impt, save) to match backupRe.
func (p Profile) backup(prefix string, names []string) error {
	dir := filepath.Join(p.Dir(), backupDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Names only have second resolution; never overwrite an earlier backup.
	var path string
	for t := time.Now().UTC(); ; t = t.Add(time.Second) {
		path = filepath.Join(dir, fmt.Sprintf("%s_%s.zip", prefix, t.Format(backupTime)))
		_, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return err
		}
	}
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(out)
	for _, n := range names {
		if err := addToZip(zw, filepath.Join(p.Dir(), n), n); err != nil {
			zw.Close()
			out.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func addToZip(zw *zip.Writer, path, name string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, in)
	return err
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Backup is one backup zip of a profile.
type Backup struct {
	Name string
	Time time.Time
}

// Backups lists the backups of the profile, newest first.
func (p Profile) Backups() ([]Backup, error) {
	entries, err := os.ReadDir(filepath.Join(p.Dir(), backupDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Backup
	for _, e := range entries {
		m := backupRe.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		t, err := time.Parse(backupTime, m[2])
		if err != nil {
			continue
		}
		out = append(out, Backup{Name: e.Name(), Time: t})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out, nil
}

// BackupFiles lists the settings files inside a backup.
func (p Profile) BackupFiles(b Backup) ([]File, error) {
	zr, err := zip.OpenReader(filepath.Join(p.Dir(), backupDir, b.Name))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	var out []File
	for _, f := range zr.File {
		if file, ok := parseFile(f.Name, p.Name); ok {
			out = append(out, file)
		}
	}
	return out, nil
}

// Restore writes the files of a backup back into the profile and deletes the backup.
func (p Profile) Restore(b Backup) error {
	path := filepath.Join(p.Dir(), backupDir, b.Name)
	zr, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		if _, ok := parseFile(f.Name, p.Name); !ok {
			continue // only plain settings file names, never paths
		}
		if err := extract(f, filepath.Join(p.Dir(), f.Name)); err != nil {
			zr.Close()
			return err
		}
	}
	zr.Close()
	return os.Remove(path)
}

func extract(f *zip.File, dst string) error {
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// ImportCandidates lists the settings files of all other profiles of the same server.
func (p Profile) ImportCandidates() ([]File, error) {
	profiles, err := p.Store.Profiles(p.Server)
	if err != nil {
		return nil, err
	}
	var out []File
	for _, name := range profiles {
		if name == p.Name {
			continue
		}
		files, err := listFiles(filepath.Join(p.Store.Base, p.Server, name), name)
		if err != nil {
			return nil, err
		}
		out = append(out, files...)
	}
	return out, nil
}

// Import copies files from other profiles of the same server into this profile.
// Files that would be overwritten are backed up first.
func (p Profile) Import(files []File) error {
	var names []string
	for _, f := range files {
		names = append(names, fileName(f.Kind, f.ID))
	}
	if err := p.backupExisting("impt", names); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	for _, f := range files {
		src := filepath.Join(p.Store.Base, p.Server, f.Profile, fileName(f.Kind, f.ID))
		if err := copyFile(src, filepath.Join(p.Dir(), fileName(f.Kind, f.ID))); err != nil {
			return err
		}
	}
	return nil
}

// LatestAccount returns the ID of the most recently modified account file.
// EVE writes it when an account logs out, which is how accounts are matched to characters.
func (p Profile) LatestAccount() (string, error) {
	files, err := p.Files()
	if err != nil {
		return "", err
	}
	var id string
	var latest time.Time
	for _, f := range files {
		if f.Kind != User {
			continue
		}
		info, err := os.Stat(filepath.Join(p.Dir(), f.Name))
		if err != nil {
			return "", err
		}
		if id == "" || info.ModTime().After(latest) {
			id, latest = f.ID, info.ModTime()
		}
	}
	if id == "" {
		return "", errors.New("no account files in this profile")
	}
	return id, nil
}
