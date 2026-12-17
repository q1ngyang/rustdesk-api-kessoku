package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/oschwald/maxminddb-golang"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// Read an offline combined deployment. Do not migrate the source database or
// replace its root-owned manifest. Emit the portable format only for the
// bundled, single-center SQLite layout.
func combinedPlan(root string) (sitePlan, error) {
	var d struct{ API, ID, Web string }
	var p sitePlan
	read := func(name string) ([]byte, error) {
		path := filepath.Join(root, name)
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() || st.Size() > 2<<20 {
			return nil, errors.New("invalid combined deployment file: " + name)
		}
		return os.ReadFile(path)
	}
	b, e := read("domains.json")
	if e != nil {
		return p, e
	}
	if e = json.Unmarshal(b, &d); e != nil {
		return p, e
	}
	id, e := read("state/instance-id")
	if e != nil {
		return p, e
	}
	pub, e := read("api/id_ed25519.pub")
	if e != nil {
		return p, e
	}
	cfg, e := read("api/config.yaml")
	if e != nil {
		return p, e
	}
	var profile struct{ Gorm struct{ Type string } }
	bound, e := read("bound")
	if e != nil {
		return p, e
	}
	if yaml.Unmarshal(cfg, &profile) != nil || profile.Gorm.Type != "sqlite" || strings.TrimSpace(string(bound)) != fmt.Sprintf("%x", sha256.Sum256(append(cfg, pub...))) {
		return p, errors.New("expected an unmodified combined SQLite profile")
	}
	if _, e = read("installed"); e != nil {
		return p, e
	}
	p = sitePlan{Host: d.API, Server: d.ID, Relay: d.ID, Web: d.Web, Instance: strings.TrimSpace(string(id)), PublicKey: strings.TrimSpace(string(pub)), Mode: "local"}
	return p, validateSite(p)
}

func offlineExport(home *string) *cobra.Command {
	var output string
	c := &cobra.Command{Use: "export", Short: "Export a stopped guided or combined SQLite site", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		root, e := filepath.Abs(*home)
		if e != nil {
			return e
		}
		live := filepath.Join(root, "live")
		path, e := filepath.Abs(output)
		if e != nil {
			return e
		}
		if strings.HasPrefix(path, live+"/") {
			return errors.New("choose an output outside live")
		}
		if file, e := os.Open(filepath.Join(root, ".lock")); e == nil {
			defer file.Close()
			if syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
				return errors.New("stop the site before exporting")
			}
		} else if !os.IsNotExist(e) {
			return e
		}
		var legacy *sitePlan
		if _, e = os.Stat(filepath.Join(live, "site.json")); os.IsNotExist(e) {
			p, e := combinedPlan(live)
			if e != nil {
				return e
			}
			legacy = &p
		} else if _, e = loadPlan(live); e != nil {
			return e
		}
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return e
		}
		complete := false
		defer func() {
			f.Close()
			if !complete {
				os.Remove(path)
			}
		}()
		if e = zipSite(live, f, legacy); e != nil {
			return e
		}
		if e = f.Sync(); e != nil {
			return e
		}
		if e = f.Close(); e != nil {
			return e
		}
		st, e := os.Stat(path)
		if e != nil || st.Size() > transferLimit {
			return errors.New("backup exceeds the portable size limit")
		}
		z, e := zip.OpenReader(path)
		if e != nil {
			return e
		}
		defer z.Close()
		stage, e := os.MkdirTemp(filepath.Dir(path), ".verify-")
		if e != nil {
			return e
		}
		defer os.RemoveAll(stage)
		if e = unpackSite(stage, &z.Reader); e != nil {
			return e
		}
		complete = true
		fmt.Fprintln(cmd.OutOrStdout(), "Backup verified. Protect this file like a private key.")
		return nil
	}}
	c.Flags().StringVar(&output, "output", "starrydesk.zip", "new private ZIP file")
	return c
}

// The server chooses every destination. User-supplied filenames and paths
// never become part of the deployment.
func (s *setupServer) prepareUpload(dir string, r *http.Request, w http.ResponseWriter) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<30)
	reader, e := r.MultipartReader()
	if e != nil {
		return errors.New("MMDB")
	}
	part, e := reader.NextPart()
	if e != nil || part.FormName() != "site" {
		return errors.New("ADMIN")
	}
	var input installRequest
	b, e := io.ReadAll(io.LimitReader(part, 8193))
	if e != nil || len(b) > 8192 || json.Unmarshal(b, &input) != nil {
		return errors.New("ADMIN")
	}
	input.Host = s.host
	if e = s.prepare(dir, input); e != nil {
		return e
	}
	names := map[string]string{"country": "Country", "city": "City", "asn": "ASN"}
	for {
		file, e := reader.NextPart()
		if e == io.EOF {
			return nil
		}
		if e != nil || names[file.FormName()] == "" || input.Mode == "existing" || input.GeoDownload {
			return errors.New("MMDB")
		}
		kind := names[file.FormName()]
		delete(names, file.FormName())
		if e = writeDatabase(dir, kind, file); e != nil {
			return e
		}
	}
}
func writeDatabase(root, kind string, f io.Reader) error {
	dir := filepath.Join(root, "hbbs", "mmdb")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	name := "GeoLite2-" + kind + ".mmdb"
	path := filepath.Join(dir, name)
	out, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	n, e := io.Copy(out, io.LimitReader(f, 512<<20+1))
	closeErr := out.Close()
	if e != nil || closeErr != nil || n < 1024 || n > 512<<20 {
		return errors.New("MMDB")
	}
	db, e := maxminddb.Open(path)
	if e != nil {
		return errors.New("MMDB")
	}
	defer db.Close()
	if !strings.Contains(strings.ToUpper(db.Metadata.DatabaseType), strings.ToUpper(kind)) || db.Verify() != nil {
		return errors.New("MMDB")
	}
	return nil
}
