package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const transferLimit int64 = 2 << 30
const archiveLimit int64 = 8 << 30

type siteManifest struct {
	Version int
	Files   map[string]string
}

func siteFile(name string) bool {
	top, _, ok := strings.Cut(name, "/")
	return fs.ValidPath(name) && !strings.Contains(name, "\\") && (name == "site.json" || ok && slices.Contains([]string{"hbbs", "data", "agent", "shared", "api", "relay", "config", "state"}, top))
}
func zipSite(dir string, out io.Writer, legacy *sitePlan) error {
	z := zip.NewWriter(out)
	manifest := siteManifest{1, map[string]string{}}
	total := int64(0)
	e := filepath.WalkDir(dir, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		name, e := filepath.Rel(dir, path)
		if e != nil {
			return e
		}
		if legacy != nil && slices.Contains([]string{"manifest.json", "domains.json", "bound", "installed"}, name) {
			return nil
		}
		if name == "runtime" {
			return filepath.SkipDir
		}
		if d.IsDir() || name == "resources" {
			return nil
		}
		if !siteFile(name) || !d.Type().IsRegular() || len(manifest.Files) >= 100000 {
			return errors.New("ARCHIVE")
		}
		f, e := os.Open(path)
		if e != nil {
			return e
		}
		defer f.Close()
		w, e := z.Create(name)
		if e != nil {
			return e
		}
		h := sha256.New()
		n, e := io.Copy(io.MultiWriter(h, w), io.LimitReader(f, archiveLimit-total+1))
		if e != nil {
			return e
		}
		total += n
		if total > archiveLimit {
			return errors.New("ARCHIVE")
		}
		manifest.Files[name] = hex.EncodeToString(h.Sum(nil))
		return nil
	})
	if e != nil {
		return e
	}
	if legacy != nil {
		b, _ := json.Marshal(legacy)
		w, e := z.Create("site.json")
		if e != nil {
			return e
		}
		if _, e = w.Write(b); e != nil {
			return e
		}
		hash := sha256.Sum256(b)
		manifest.Files["site.json"] = hex.EncodeToString(hash[:])
	}
	w, e := z.Create("manifest.json")
	if e != nil {
		return e
	}
	if e = json.NewEncoder(w).Encode(manifest); e != nil {
		return e
	}
	return z.Close()
}
func (s *setupServer) snapshot(dir string) (string, error) {
	f, e := os.CreateTemp(dir, ".snapshot-")
	if e != nil {
		return "", e
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(f.Name())
		}
	}()
	if e = zipSite(s.live, f, nil); e != nil {
		return "", e
	}
	if e = f.Sync(); e != nil {
		return "", e
	}
	st, e := f.Stat()
	if e != nil {
		return "", e
	}
	if st.Size() > transferLimit {
		return "", errors.New("ARCHIVE")
	}
	ok = true
	return f.Name(), nil
}
func (s *setupServer) beforeUpgrade() error {
	dir := filepath.Join(s.home, "backups")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	name, e := s.snapshot(dir)
	if e != nil {
		return e
	}
	defer os.Remove(name)
	if e = os.Rename(name, filepath.Join(dir, "pre-upgrade-"+time.Now().UTC().Format("20060102T150405.000000000Z")+".zip")); e != nil {
		return e
	}
	files, e := os.ReadDir(dir)
	if e != nil {
		return e
	}
	count := 0
	for i := len(files) - 1; i >= 0; i-- {
		n := files[i].Name()
		if strings.HasPrefix(n, "pre-upgrade-") && strings.HasSuffix(n, ".zip") {
			count++
			if count > 3 {
				os.Remove(filepath.Join(dir, n))
			}
		}
	}
	return nil
}
func (s *setupServer) sendBackup(w http.ResponseWriter, r *http.Request) {
	s.stop()
	name, e := s.snapshot(s.home)
	if name != "" {
		defer os.Remove(name)
	}
	if err := s.start(false); err != nil {
		log.Printf("restart after snapshot: %v", err)
		http.Error(w, "START", 500)
		return
	}
	if e != nil {
		log.Printf("backup: %v", e)
		http.Error(w, setupReason(e), 500)
		return
	}
	f, e := os.Open(name)
	if e != nil {
		http.Error(w, "STORAGE", 500)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Disposition", "attachment; filename=starrydesk-"+time.Now().UTC().Format("20060102T150405Z")+".zip")
	w.Header().Set("Content-Type", "application/zip")
	s.mu.Unlock()
	defer s.mu.Lock()
	http.ServeContent(w, r, "backup.zip", time.Time{}, f)
}
func unpackSite(dir string, z *zip.Reader) error {
	bad := errors.New("ARCHIVE")
	if len(z.File) > 100001 {
		return bad
	}
	var m siteManifest
	f, e := z.Open("manifest.json")
	if e != nil {
		return bad
	}
	e = json.NewDecoder(io.LimitReader(f, 16<<20)).Decode(&m)
	f.Close()
	if e != nil || m.Version != 1 || len(m.Files) != len(z.File)-1 {
		return bad
	}
	left := archiveLimit
	for _, item := range z.File {
		name := item.Name
		if name == "manifest.json" {
			continue
		}
		if !siteFile(name) || !item.Mode().IsRegular() || item.UncompressedSize64 > uint64(left) || m.Files[name] == "" {
			return bad
		}
		path := filepath.Join(dir, name)
		if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return e
		}
		dest, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return bad
		}
		src, e := item.Open()
		if e != nil {
			dest.Close()
			return bad
		}
		h := sha256.New()
		n, e := io.Copy(io.MultiWriter(h, dest), io.LimitReader(src, left+1))
		src.Close()
		err := dest.Close()
		left -= n
		if e != nil || err != nil || left < 0 || m.Files[name] != hex.EncodeToString(h.Sum(nil)) {
			return bad
		}
		delete(m.Files, name)
	}
	if len(m.Files) > 0 {
		return bad
	}
	for _, sub := range []string{"api", "data", "hbbs", "state", "config", "relay", "shared", "agent", "runtime"} {
		if e = os.MkdirAll(filepath.Join(dir, sub), 0700); e != nil {
			return e
		}
	}
	p, e := loadPlan(dir)
	if e != nil {
		return bad
	}
	required := []string{"data/rustdeskapi.db", "data/totp.key", "api/access.pem", "api/id_ed25519.pub", "state/instance-id"}
	if p.Mode != "existing" {
		required = append(required, "hbbs/id_ed25519", "hbbs/id_ed25519.pub", "api/control.pem", "agent/service-jwks.json", "shared/local-control.token", "config/config.yaml")
	}
	if p.Mode == "local" {
		required = append(required, "relay/telemetry")
	}
	for _, path := range required {
		st, e := os.Stat(filepath.Join(dir, path))
		if e != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			return bad
		}
	}
	for path, value := range map[string]string{"state/instance-id": p.Instance, "api/id_ed25519.pub": p.PublicKey, "hbbs/id_ed25519.pub": p.PublicKey} {
		if p.Mode == "existing" && strings.HasPrefix(path, "hbbs/") {
			continue
		}
		b, e := os.ReadFile(filepath.Join(dir, path))
		if e != nil || strings.TrimSpace(string(b)) != value {
			return bad
		}
	}
	return checkData(dir)
}
func (s *setupServer) restore(dir string, src io.Reader) error {
	file, e := os.CreateTemp(s.home, ".upload-")
	if e != nil {
		return e
	}
	defer os.Remove(file.Name())
	defer file.Close()
	n, e := io.Copy(file, io.LimitReader(src, transferLimit+1))
	if e != nil || n > transferLimit {
		return errors.New("ARCHIVE")
	}
	z, e := zip.NewReader(file, n)
	if e != nil {
		return errors.New("ARCHIVE")
	}
	return unpackSite(dir, z)
}
