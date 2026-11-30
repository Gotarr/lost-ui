package eve

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// setup builds <tmp>/x_eve_tq_tranquility/{settings_Default,settings_Other}.
func setup(t *testing.T) Profile {
	t.Helper()
	base := t.TempDir()
	server := "c_eve_sharedcache_tq_tranquility"
	for _, dir := range []string{"settings_Default", "settings_Other", "cache"} {
		if err := os.MkdirAll(filepath.Join(base, server, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Join(base, "f_games_eve_frontier_stillness_x"), 0o755)
	p := Profile{Store: Store{Base: base}, Server: server, Name: "settings_Default"}
	write(t, p.Dir(), "core_char_1.dat", "one")
	write(t, p.Dir(), "core_char_2.dat", "two")
	write(t, p.Dir(), "core_char_3.dat", "three")
	write(t, p.Dir(), "core_user_10.dat", "acc10")
	write(t, p.Dir(), "core_user_20.dat", "acc20")
	write(t, p.Dir(), "core_char_('char', None, 'dat').dat", "junk")
	write(t, p.Dir(), "prefs.ini", "")
	return p
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLocation(t *testing.T) {
	p := setup(t)
	servers, err := p.Store.Servers()
	if err != nil || !reflect.DeepEqual(servers, []string{p.Server}) {
		t.Fatalf("Servers = %v, %v", servers, err)
	}
	sv, prof, err := p.Store.DefaultLocation()
	if err != nil || sv != p.Server || prof != "settings_Default" {
		t.Fatalf("DefaultLocation = %q %q %v", sv, prof, err)
	}
}

func TestFiles(t *testing.T) {
	p := setup(t)
	files, err := p.Files()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 5 {
		t.Fatalf("got %d files: %v", len(files), files)
	}
	if files[0] != (File{Profile: "settings_Default", Name: "core_char_1.dat", ID: "1", Kind: Char}) {
		t.Errorf("first file = %+v", files[0])
	}
}

func TestCopyBackupRestore(t *testing.T) {
	p := setup(t)
	if err := p.Copy(Char, "1", []string{"2", "3"}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"core_char_2.dat", "core_char_3.dat"} {
		if got := read(t, p.Dir(), n); got != "one" {
			t.Errorf("%s = %q, want copy of source", n, got)
		}
	}
	backups, err := p.Backups()
	if err != nil || len(backups) != 1 {
		t.Fatalf("Backups = %v, %v", backups, err)
	}
	if time.Since(backups[0].Time) > time.Minute {
		t.Errorf("backup time %v not parsed as now (UTC)", backups[0].Time)
	}
	files, err := p.BackupFiles(backups[0])
	if err != nil || len(files) != 2 {
		t.Fatalf("BackupFiles = %v, %v", files, err)
	}
	if err := p.Restore(backups[0]); err != nil {
		t.Fatal(err)
	}
	if got := read(t, p.Dir(), "core_char_2.dat"); got != "two" {
		t.Errorf("after restore core_char_2.dat = %q", got)
	}
	if b, _ := p.Backups(); len(b) != 0 {
		t.Errorf("backup not removed after restore: %v", b)
	}
}

func TestCopyBoth(t *testing.T) {
	p := setup(t)
	if err := p.CopyBoth("1", "10", []string{"2"}, []string{"20"}); err != nil {
		t.Fatal(err)
	}
	if read(t, p.Dir(), "core_char_2.dat") != "one" || read(t, p.Dir(), "core_user_20.dat") != "acc10" {
		t.Error("files not copied")
	}
	b, _ := p.Backups()
	if len(b) != 1 || b[0].Name[:5] != "alls_" {
		t.Errorf("backups = %v", b)
	}
}

func TestOldBackupNamesParse(t *testing.T) {
	p := setup(t)
	os.MkdirAll(filepath.Join(p.Dir(), backupDir), 0o755)
	write(t, filepath.Join(p.Dir(), backupDir), "char_20200314-101112.zip", "")
	write(t, filepath.Join(p.Dir(), backupDir), "notabackup.zip", "")
	b, err := p.Backups()
	if err != nil || len(b) != 1 {
		t.Fatalf("Backups = %v, %v", b, err)
	}
	if want := time.Date(2020, 3, 14, 10, 11, 12, 0, time.UTC); !b[0].Time.Equal(want) {
		t.Errorf("time = %v, want %v", b[0].Time, want)
	}
}

func TestImport(t *testing.T) {
	p := setup(t)
	other := filepath.Join(p.Store.Base, p.Server, "settings_Other")
	write(t, other, "core_char_99.dat", "imported")
	cands, err := p.ImportCandidates()
	if err != nil || len(cands) != 1 || cands[0].Profile != "settings_Other" {
		t.Fatalf("ImportCandidates = %v, %v", cands, err)
	}
	if err := p.Import(cands); err != nil {
		t.Fatal(err)
	}
	if read(t, p.Dir(), "core_char_99.dat") != "imported" {
		t.Error("not imported")
	}
}

func TestLatestAccount(t *testing.T) {
	p := setup(t)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(filepath.Join(p.Dir(), "core_user_10.dat"), old, old)
	id, err := p.LatestAccount()
	if err != nil || id != "20" {
		t.Fatalf("LatestAccount = %q, %v", id, err)
	}
}

func TestLinks(t *testing.T) {
	s := Store{Base: t.TempDir()}
	if l, err := s.Links(); err != nil || l != nil {
		t.Fatalf("empty Links = %v, %v", l, err)
	}
	write(t, s.Base, linkFile, `[{"accId":"10","charIds":["1","2"]}]`) // old Electron format
	if err := s.SetLink("20", []string{"3"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetLink("10", nil); err != nil {
		t.Fatal(err)
	}
	l, err := s.Links()
	if err != nil || !reflect.DeepEqual(l, []Link{{AccID: "20", CharIDs: []string{"3"}}}) {
		t.Fatalf("Links = %v, %v", l, err)
	}

	// Editing a link keeps its position.
	s.SetLink("30", []string{"4"})
	if err := s.SetLink("20", []string{"3", "5"}); err != nil {
		t.Fatal(err)
	}
	l, _ = s.Links()
	want := []Link{{AccID: "20", CharIDs: []string{"3", "5"}}, {AccID: "30", CharIDs: []string{"4"}}}
	if !reflect.DeepEqual(l, want) {
		t.Fatalf("after edit Links = %v, want %v", l, want)
	}
}
