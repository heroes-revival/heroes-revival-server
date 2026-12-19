package save

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"revival/internal/testutil"
)

func fixedNow() func() time.Time {
	t := time.Date(2026, 12, 17, 20, 0, 0, 0, time.UTC)
	return func() time.Time { t = t.Add(time.Second); return t }
}

func TestNewSaveIsCreatedAndReopened(t *testing.T) {
	dir := testutil.TempDir(t)
	s, err := Open(dir, fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	id := s.View().PlayerID
	if id < 100000000 {
		t.Fatalf("player id %d is out of range", id)
	}
	if err := s.Update(func(a *Account) error { a.Name = "Tamer"; a.Bits = 300; return nil }); err != nil {
		t.Fatal(err)
	}
	again, err := Open(dir, fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	got := again.View()
	if got.PlayerID != id || got.Name != "Tamer" || got.Bits != 300 {
		t.Fatalf("reopened save differs: %+v", got)
	}
}

func TestFailedUpdateChangesNothing(t *testing.T) {
	s, err := Open(testutil.TempDir(t), fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("not enough Bits")
	err = s.Update(func(a *Account) error { a.Bits = 999; return boom })
	if !errors.Is(err, boom) {
		t.Fatalf("expected the handler error, got %v", err)
	}
	if s.View().Bits != 0 {
		t.Fatal("a failed update leaked into the save")
	}
}

func TestLeftoverTempFileFromACrashIsIgnored(t *testing.T) {
	dir := testutil.TempDir(t)
	s, _ := Open(dir, fixedNow())
	_ = s.Update(func(a *Account) error { a.Bits = 50; return nil })
	// A crash in the middle of a write leaves a half-written .tmp next to the real file.
	if err := os.WriteFile(filepath.Join(dir, fileName+".tmp"), []byte(`{"format":"heroes-rev`), 0o644); err != nil {
		t.Fatal(err)
	}
	again, err := Open(dir, fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	if again.View().Bits != 50 {
		t.Fatal("the last good save was not kept")
	}
	if _, err := os.Stat(filepath.Join(dir, fileName+".tmp")); !os.IsNotExist(err) {
		t.Fatal("the leftover temp file was not cleaned up")
	}
}

func TestDamagedSaveFallsBackToNewestBackup(t *testing.T) {
	dir := testutil.TempDir(t)
	s, _ := Open(dir, fixedNow())
	_ = s.Update(func(a *Account) error { a.Bits = 70; return nil })
	if _, err := Open(dir, fixedNow()); err != nil { // the start makes a backup with 70 Bits
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	again, err := Open(dir, fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	if again.View().Bits != 70 {
		t.Fatalf("expected the backup with 70 Bits, got %d", again.View().Bits)
	}
	if len(again.Notes) == 0 || !strings.Contains(again.Notes[0], "damaged") {
		t.Fatalf("the player was not told: %v", again.Notes)
	}
}

func TestChecksumCatchesSilentDamage(t *testing.T) {
	dir := testutil.TempDir(t)
	s, _ := Open(dir, fixedNow())
	_ = s.Update(func(a *Account) error { a.Bits = 10; return nil })
	data, _ := os.ReadFile(filepath.Join(dir, fileName))
	tampered := strings.Replace(string(data), `"bits": 10`, `"bits": 99999`, 1)
	if tampered == string(data) {
		t.Fatal("test setup: field not found")
	}
	name := filepath.Join(testutil.TempDir(t), "edited.json")
	_ = os.WriteFile(name, []byte(tampered), 0o644)
	if _, err := readFile(name); err == nil {
		t.Fatal("a changed file with the old checksum was accepted")
	}
}

func TestHandEditedSaveWithoutChecksumIsAccepted(t *testing.T) {
	dir := testutil.TempDir(t)
	s, _ := Open(dir, fixedNow())
	data, _ := os.ReadFile(filepath.Join(dir, fileName))
	lines := strings.Split(string(data), "\n")
	var kept []string
	for _, l := range lines {
		if !strings.Contains(l, `"checksum"`) {
			kept = append(kept, l)
		}
	}
	edited := strings.Replace(strings.Join(kept, "\n"), `"bits": 0`, `"bits": 1234`, 1)
	name := filepath.Join(testutil.TempDir(t), "edited.json")
	_ = os.WriteFile(name, []byte(edited), 0o644)
	if err := s.Import(name); err != nil {
		t.Fatal(err)
	}
	if s.View().Bits != 1234 {
		t.Fatal("hand edit was not applied")
	}
}

func TestExportThenImportOnAnotherComputer(t *testing.T) {
	first, _ := Open(testutil.TempDir(t), fixedNow())
	_ = first.Update(func(a *Account) error { a.Name = "Mover"; a.Level = 7; return nil })
	file := filepath.Join(testutil.TempDir(t), "my-save.json")
	if err := first.Export(file); err != nil {
		t.Fatal(err)
	}
	second, _ := Open(testutil.TempDir(t), fixedNow())
	if err := second.Import(file); err != nil {
		t.Fatal(err)
	}
	if got := second.View(); got.Name != "Mover" || got.Level != 7 || got.PlayerID != first.View().PlayerID {
		t.Fatalf("imported save differs: %+v", got)
	}
}

func TestImportRejectsBadFileAndKeepsCurrentSave(t *testing.T) {
	s, _ := Open(testutil.TempDir(t), fixedNow())
	_ = s.Update(func(a *Account) error { a.Bits = 5; return nil })
	bad := filepath.Join(testutil.TempDir(t), "bad.json")
	_ = os.WriteFile(bad, []byte(`{"format":"something-else","account":{}}`), 0o644)
	if err := s.Import(bad); err == nil {
		t.Fatal("a file that is not a save was imported")
	}
	if s.View().Bits != 5 {
		t.Fatal("the current save changed after a rejected import")
	}
}

func TestSaveFromNewerServerIsRefused(t *testing.T) {
	a := NewAccount(time.Now())
	a.Schema = SchemaVersion + 1
	if err := migrate(a); err == nil || !strings.Contains(err.Error(), "newer server") {
		t.Fatalf("expected a clear refusal, got %v", err)
	}
}

func TestBackupsAreLimited(t *testing.T) {
	dir := testutil.TempDir(t)
	now := fixedNow()
	for i := 0; i < keepBackups+5; i++ {
		if _, err := Open(dir, now); err != nil {
			t.Fatal(err)
		}
	}
	s, _ := Open(dir, now)
	files, _ := s.backups()
	if len(files) != keepBackups {
		t.Fatalf("expected %d backups, found %d", keepBackups, len(files))
	}
}

func TestReceiptsAreCapped(t *testing.T) {
	a := NewAccount(time.Now())
	for i := 0; i < MaxReceipts+10; i++ {
		a.AddReceipt(string(rune('a'+i%26))+strings.Repeat("x", i), time.Now(), []byte(`{}`))
	}
	if len(a.Receipts) != MaxReceipts {
		t.Fatalf("kept %d receipts", len(a.Receipts))
	}
}
