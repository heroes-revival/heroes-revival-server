// Package save keeps the player's progress on disk.
//
// The whole save is one JSON file, save/account.json. Every change is written
// to a temporary file first, flushed to disk and then renamed over the old
// file, so a crash or a power cut leaves either the old save or the new one,
// never half of each. A copy is kept in save/backups each time the server
// starts. See docs/your-save.md.
package save

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	fileName    = "account.json"
	backupDir   = "backups"
	keepBackups = 10
	fileFormat  = "heroes-revival-save"
)

// envelope is the file on disk: the account plus a checksum that lets us notice
// a damaged file. Editing account.json by hand is fine: delete the checksum
// line and the server accepts the file and writes a new one.
type envelope struct {
	Format   string          `json:"format"`
	SavedAt  time.Time       `json:"saved_at"`
	Checksum string          `json:"checksum,omitempty"` // sha256 of the "account" value
	Account  json.RawMessage `json:"account"`
}

// Store owns the save folder. It is safe for concurrent use.
type Store struct {
	dir string
	now func() time.Time

	mu      sync.Mutex
	account *Account

	// Notes collects things the player should know about, such as a damaged
	// save that was replaced by a backup. The launcher prints them.
	Notes []string
}

// Open loads the save in dir, or starts a new one if there is none.
func Open(dir string, now func() time.Time) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, backupDir), 0o755); err != nil {
		return nil, fmt.Errorf("cannot create the save folder %s: %w", dir, err)
	}
	s := &Store{dir: dir, now: now}
	_ = os.Remove(s.path() + ".tmp") // an unfinished write from a crash; the real file is intact

	account, err := readFile(s.path())
	switch {
	case errors.Is(err, os.ErrNotExist):
		account = NewAccount(now())
		if err := s.write(account); err != nil {
			return nil, err
		}
		s.Notes = append(s.Notes, "Started a new save.")
	case err != nil:
		damaged := s.path() + ".damaged-" + now().Format("20060102-150405")
		_ = os.Rename(s.path(), damaged)
		account, err = s.newestGoodBackup()
		if err != nil {
			return nil, fmt.Errorf("the save is damaged and no backup could be read (damaged copy kept at %s): %w", damaged, err)
		}
		if err := s.write(account); err != nil {
			return nil, err
		}
		s.Notes = append(s.Notes, "Your save was damaged, so the newest backup was restored. The damaged file was kept as "+filepath.Base(damaged)+".")
	}
	s.account = account
	if err := s.backup(); err != nil {
		s.Notes = append(s.Notes, "Could not write a backup: "+err.Error())
	}
	return s, nil
}

func (s *Store) path() string { return filepath.Join(s.dir, fileName) }

// Dir is the save folder.
func (s *Store) Dir() string { return s.dir }

// View gives read-only access to a copy of the account.
func (s *Store) View() *Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.account)
}

// Update changes the account. fn works on a copy; if it returns an error,
// nothing changes. Otherwise the copy is written to disk before Update returns,
// so the game is only answered after its progress is safe.
func (s *Store) Update(fn func(a *Account) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := clone(s.account)
	if err := fn(next); err != nil {
		return err
	}
	if err := s.write(next); err != nil {
		return err
	}
	s.account = next
	return nil
}

// UpdateWithBackup is Update, but the save as it was is kept as a backup
// before the change is written. Without the backup nothing changes.
func (s *Store) UpdateWithBackup(fn func(a *Account) error) error {
	return s.Update(func(a *Account) error {
		if err := fn(a); err != nil {
			return err
		}
		if err := s.backupLocked(); err != nil {
			return fmt.Errorf("could not back up the save, so nothing was changed: %w", err)
		}
		return nil
	})
}

// Export writes a copy of the save to target, for moving to another computer.
func (s *Store) Export(target string) error {
	data, err := s.Data()
	if err != nil {
		return err
	}
	return writeAtomic(target, data)
}

// Data is the save as it would be in a file.
func (s *Store) Data() ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return encode(s.account, s.now())
}

// ImportData is Import for a save that is not in a file yet.
func (s *Store) ImportData(data []byte) error {
	f, err := os.CreateTemp(s.dir, "import-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	return s.Import(f.Name())
}

// Import replaces the save with the file at source. The current save is kept
// as a backup first. The file is fully checked before anything changes.
func (s *Store) Import(source string) error {
	account, err := readFile(source)
	if err != nil {
		return fmt.Errorf("%s is not a usable save: %w", filepath.Base(source), err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.backupLocked(); err != nil {
		return fmt.Errorf("could not back up the current save, so nothing was imported: %w", err)
	}
	if err := s.write(account); err != nil {
		return err
	}
	s.account = account
	return nil
}

func (s *Store) write(a *Account) error {
	data, err := encode(a, s.now())
	if err != nil {
		return err
	}
	return writeAtomic(s.path(), data)
}

func (s *Store) backup() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.backupLocked()
}

func (s *Store) backupLocked() error {
	data, err := os.ReadFile(s.path())
	if err != nil {
		return err
	}
	// Backups are numbered, so "newest" never depends on the computer's clock.
	backups, _ := s.backups()
	next := 1
	if len(backups) > 0 {
		next = backupNumber(backups[len(backups)-1]) + 1
	}
	name := fmt.Sprintf("account-%06d-%s.json", next, s.now().Format("20060102-150405"))
	if err := writeAtomic(filepath.Join(s.dir, backupDir, name), data); err != nil {
		return err
	}
	backups, _ = s.backups()
	for len(backups) > keepBackups {
		_ = os.Remove(backups[0])
		backups = backups[1:]
	}
	return nil
}

// backupNumber reads the sequence number from a backup file name.
func backupNumber(name string) int {
	var n int
	_, _ = fmt.Sscanf(filepath.Base(name), "account-%06d-", &n)
	return n
}

// backups lists backup files, oldest first.
func (s *Store) backups() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.dir, backupDir))
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "account-") && strings.HasSuffix(e.Name(), ".json") {
			files = append(files, filepath.Join(s.dir, backupDir, e.Name()))
		}
	}
	sort.Slice(files, func(i, j int) bool { return backupNumber(files[i]) < backupNumber(files[j]) })
	return files, nil
}

func (s *Store) newestGoodBackup() (*Account, error) {
	files, err := s.backups()
	if err != nil {
		return nil, err
	}
	for i := len(files) - 1; i >= 0; i-- {
		if a, err := readFile(files[i]); err == nil {
			return a, nil
		}
	}
	return nil, errors.New("no readable backup")
}

func encode(a *Account, now time.Time) ([]byte, error) {
	account, err := json.MarshalIndent(a, "  ", "  ")
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(compact(account))
	env := envelope{Format: fileFormat, SavedAt: now.UTC(), Checksum: hex.EncodeToString(sum[:]), Account: account}
	data, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func readFile(name string) (*Account, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("not valid JSON: %w", err)
	}
	if env.Format != fileFormat || len(env.Account) == 0 {
		return nil, errors.New("not a save file")
	}
	if env.Checksum != "" {
		sum := sha256.Sum256(compact(env.Account))
		if hex.EncodeToString(sum[:]) != env.Checksum {
			return nil, errors.New("checksum does not match (the file is damaged, or was edited without removing the checksum line)")
		}
	}
	var a Account
	dec := json.NewDecoder(bytes.NewReader(env.Account))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return nil, fmt.Errorf("unexpected content: %w", err)
	}
	if err := migrate(&a); err != nil {
		return nil, err
	}
	return &a, nil
}

// compact removes formatting so the checksum does not depend on indentation.
func compact(raw []byte) []byte {
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return raw
	}
	return b.Bytes()
}

// writeAtomic writes data to name so that name always holds either the old or
// the new content, even if the computer stops in the middle.
func writeAtomic(name string, data []byte) error {
	tmp := name + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, name); err != nil {
		return err
	}
	// Make the rename itself durable. Not supported on Windows, where the
	// rename is already safe once it returns.
	if dir, err := os.Open(filepath.Dir(name)); err == nil {
		_ = dir.Sync()
		dir.Close()
	}
	return nil
}

func clone(a *Account) *Account {
	data, err := json.Marshal(a)
	if err != nil {
		panic("save: account cannot be copied: " + err.Error())
	}
	var c Account
	if err := json.Unmarshal(data, &c); err != nil {
		panic("save: account cannot be copied: " + err.Error())
	}
	return &c
}
