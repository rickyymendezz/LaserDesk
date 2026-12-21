// Safe saving of desk-state.json, timed backups, and the BEYOND watch.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	backupEvery = 10 * time.Minute // at most one routine backup this often
	backupKeep  = 30               // newest backups kept
)

var (
	stateMu      sync.Mutex
	lastBackupAt time.Time
	backupName   = regexp.MustCompile(`^desk-state-\d{8}-\d{6}(-[a-z-]+)?\.json$`)
)

func backupDir() string { return filepath.Join(dataDir, "backups") }

// writeFileAtomic writes to a temporary file next to path and then renames it
// over path, so a crash or power cut mid-save never leaves a half-written file.
func writeFileAtomic(path string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err = tmp.Write(b); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}

// validState accepts only a desk setup with at least one laser, so an empty
// or broken save can never replace a working rig setup.
func validState(b []byte) (int, error) {
	var st struct {
		Fixtures []json.RawMessage `json:"fixtures"`
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return 0, fmt.Errorf("not a Laser Desk setup (%v)", err)
	}
	if len(st.Fixtures) == 0 {
		return 0, fmt.Errorf("the setup has no lasers")
	}
	return len(st.Fixtures), nil
}

// saveState checks and writes desk-state.json. The file it replaces is copied
// to backups/ first when reason is set, or when no routine backup was made in
// the last backupEvery.
func saveState(b []byte, reason string) error {
	if _, err := validState(b); err != nil {
		return err
	}
	stateMu.Lock()
	defer stateMu.Unlock()
	old, err := os.ReadFile(statePath())
	if err == nil && !bytes.Equal(bytes.TrimSpace(old), bytes.TrimSpace(b)) {
		if reason != "" || time.Since(lastBackupAt) >= backupEvery {
			if err := makeBackup(old, reason); err != nil {
				fmt.Println("  Warning: could not back up the desk setup:", err)
			} else if reason == "" {
				lastBackupAt = time.Now()
			}
		}
	}
	return writeFileAtomic(statePath(), b)
}

func makeBackup(b []byte, reason string) error {
	if _, err := validState(b); err != nil {
		return nil // nothing worth keeping
	}
	if err := os.MkdirAll(backupDir(), 0755); err != nil {
		return err
	}
	name := "desk-state-" + time.Now().Format("20060102-150405")
	if reason != "" {
		name += "-" + reason
	}
	if err := writeFileAtomic(filepath.Join(backupDir(), name+".json"), b); err != nil {
		return err
	}
	pruneBackups()
	return nil
}

func pruneBackups() {
	list := listBackups()
	for i := backupKeep; i < len(list); i++ {
		os.Remove(filepath.Join(backupDir(), list[i]["name"].(string)))
	}
}

// listBackups returns the backups, newest first.
func listBackups() []map[string]interface{} {
	ents, _ := os.ReadDir(backupDir())
	var out []map[string]interface{}
	for _, e := range ents {
		if e.IsDir() || !backupName.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		stamp := strings.TrimSuffix(strings.TrimPrefix(e.Name(), "desk-state-"), ".json")
		reason := ""
		if len(stamp) > 15 {
			reason, stamp = stamp[16:], stamp[:15]
		}
		t, _ := time.ParseInLocation("20060102-150405", stamp, time.Local)
		lasers := 0
		if b, err := os.ReadFile(filepath.Join(backupDir(), e.Name())); err == nil {
			lasers, _ = validState(b)
		}
		out = append(out, map[string]interface{}{"name": e.Name(), "time": t.UnixMilli(), "reason": reason, "size": info.Size(), "lasers": lasers})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["name"].(string) > out[j]["name"].(string) })
	return out
}

// restoreBackup makes the named backup the current setup (backing up the
// current one first) and returns it.
func restoreBackup(name string) ([]byte, error) {
	if !backupName.MatchString(name) {
		return nil, fmt.Errorf("unknown backup")
	}
	b, err := os.ReadFile(filepath.Join(backupDir(), name))
	if err != nil {
		return nil, fmt.Errorf("backup not found")
	}
	if err := saveState(b, "before-restore"); err != nil {
		return nil, err
	}
	return b, nil
}

// watchBeyond re-checks every few seconds whether BEYOND (on this PC) still
// holds its OSC port, so the desk can raise an alert when it goes away.
// Each check holds the port for only a few microseconds.
func watchBeyond() {
	for range time.Tick(3 * time.Second) {
		cfgMu.Lock()
		host, port := cfg.OscHost, cfg.OscPort
		cfgMu.Unlock()
		p := probeLocalPort(host, port)
		link.mu.Lock()
		msg := map[string]string{"listening": "BEYOND is listening again",
			"closed": "nothing is listening - is BEYOND closed or its OSC input off?"}[p]
		if p != link.probe && link.probe != "" && msg != "" {
			fmt.Printf("  %s  BEYOND OSC port %d: %s\n", time.Now().Format("15:04:05"), port, msg)
		}
		link.probe, link.probeAt = p, time.Now()
		link.mu.Unlock()
	}
}
