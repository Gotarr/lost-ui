package eve

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCreateProfile(t *testing.T) {
	p := setup(t)
	got, err := p.Store.CreateProfile(p.Server, "PvP-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "settings_PvP-1" {
		t.Errorf("Name = %q", got.Name)
	}
	if fi, err := os.Stat(got.Dir()); err != nil || !fi.IsDir() {
		t.Fatalf("folder not created: %v", err)
	}
	for _, bad := range []string{"", "a b", "../x", "x/y", "Default", "other"} {
		if _, err := p.Store.CreateProfile(p.Server, bad); err == nil {
			t.Errorf("CreateProfile(%q) succeeded", bad)
		}
	}
}

func TestSaveTo(t *testing.T) {
	p := setup(t)
	dst, err := p.Store.CreateProfile(p.Server, "Stash")
	if err != nil {
		t.Fatal(err)
	}
	files := []File{{ID: "1", Kind: Char}, {ID: "10", Kind: User}}

	// First save into an empty profile: nothing to back up.
	if err := p.SaveTo(dst, files); err != nil {
		t.Fatal(err)
	}
	if read(t, dst.Dir(), "core_char_1.dat") != "one" || read(t, dst.Dir(), "core_user_10.dat") != "acc10" {
		t.Error("files not saved")
	}
	if b, _ := dst.Backups(); len(b) != 0 {
		t.Errorf("unexpected backups %v", b)
	}

	// Saving again overwrites and backs up the old copy in the target profile.
	write(t, p.Dir(), "core_char_1.dat", "changed")
	if err := p.SaveTo(dst, files[:1]); err != nil {
		t.Fatal(err)
	}
	if read(t, dst.Dir(), "core_char_1.dat") != "changed" {
		t.Error("not overwritten")
	}
	b, err := dst.Backups()
	if err != nil || len(b) != 1 || b[0].Name[:4] != "save" {
		t.Fatalf("Backups = %v, %v", b, err)
	}
	if err := dst.Restore(b[0]); err != nil {
		t.Fatal(err)
	}
	if read(t, dst.Dir(), "core_char_1.dat") != "one" {
		t.Error("backup did not hold the old copy")
	}

	if err := p.SaveTo(p, files); err == nil {
		t.Error("SaveTo itself succeeded")
	}
}

func TestImportBacksUpOverwritten(t *testing.T) {
	p := setup(t)
	other := filepath.Join(p.Store.Base, p.Server, "settings_Other")
	write(t, other, "core_char_1.dat", "from other")
	write(t, other, "core_char_99.dat", "new")
	cands, err := p.ImportCandidates()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Import(cands); err != nil {
		t.Fatal(err)
	}
	b, err := p.Backups()
	if err != nil || len(b) != 1 || b[0].Name[:4] != "impt" {
		t.Fatalf("Backups = %v, %v", b, err)
	}
	files, err := p.BackupFiles(b[0])
	if err != nil || len(files) != 1 || files[0].ID != "1" {
		t.Fatalf("backup holds %v, %v; want only core_char_1.dat", files, err)
	}
}

func TestBackupNamesDoNotCollide(t *testing.T) {
	p := setup(t)
	for i := 0; i < 3; i++ {
		if err := p.Copy(Char, "1", []string{"2"}); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := p.Backups(); len(b) != 3 {
		t.Errorf("got %d backups, want 3", len(b))
	}
}
