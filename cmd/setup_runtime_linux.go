package main

import (
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"gopkg.in/natefinch/lumberjack.v2"
)

type siteProcess struct {
	name   string
	launch func() *exec.Cmd
	log    *lumberjack.Logger
	cmd    *exec.Cmd
	done   chan struct{}
}

func (p *siteProcess) run() error {
	c := p.launch()
	c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	c.Stdout = p.log
	c.Stderr = p.log
	if e := c.Start(); e != nil {
		return e
	}
	fmt.Fprintf(p.log, "[%s] INFO %s process started\n", time.Now().Format(time.RFC3339), p.name)
	p.cmd = c
	done := make(chan struct{})
	p.done = done
	go func() {
		e := c.Wait()
		fmt.Fprintf(p.log, "[%s] INFO %s process stopped\n", time.Now().Format(time.RFC3339), p.name)
		if e != nil {
			log.Printf("setup %s: %s", p.name, e)
		}
		close(done)
	}()
	return nil
}
func (s *setupServer) spawn(name string, launch func() *exec.Cmd) error {
	p := &siteProcess{name: name, launch: launch, log: &lumberjack.Logger{Filename: filepath.Join(s.live, "runtime", name+".log"), MaxSize: 20, MaxBackups: 5, MaxAge: 14, Compress: true}}
	if e := p.run(); e != nil {
		log.Printf("setup %s: %s", name, e)
		return errors.New("START_" + strings.ToUpper(name))
	}
	s.group = append(s.group, p)
	return nil
}
func (s *setupServer) stop() {
	for i := len(s.group) - 1; i >= 0; i-- {
		p := s.group[i]
		p.cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-p.done:
		case <-time.After(8 * time.Second):
			p.cmd.Process.Kill()
			<-p.done
		}
		p.log.Close()
	}
	s.group = nil
}
func loadPlan(dir string) (p sitePlan, e error) {
	b, e := os.ReadFile(filepath.Join(dir, "site.json"))
	if e != nil {
		return p, e
	}
	if e = json.Unmarshal(b, &p); e != nil {
		return p, e
	}
	return p, validateSite(p)
}
func ports(p sitePlan) map[string]string {
	ports := map[string]string{"Kessoku": "21126"}
	if p.Mode != "existing" {
		ports["Starry"] = "21116"
		ports["Agent"] = "21120"
		ports["NAT"] = "21115"
	}
	if p.Mode == "local" {
		ports["Relay"] = "21117"
	}
	if p.Web != "" {
		ports["Web"] = "21122"
	}
	return ports
}
func listening(port string) bool {
	c, e := net.DialTimeout("tcp", "127.0.0.1:"+port, 200*time.Millisecond)
	if e != nil {
		return false
	}
	c.Close()
	return true
}
func (s *setupServer) checks(p sitePlan) map[string]bool {
	result := map[string]bool{}
	if s.installed {
		for name, port := range ports(p) {
			result[name] = listening(port)
		}
		if p.GeoDownload && p.Mode != "existing" {
			for _, kind := range []string{"Country", "City", "ASN"} {
				stat, e := os.Stat(filepath.Join(s.live, "hbbs", "mmdb", "GeoLite2-"+kind+".mmdb"))
				result["MMDB "+kind] = e == nil && stat.Mode().IsRegular() && stat.Size() > 0
			}
		}
	}
	return result
}
func (s *setupServer) install(r *http.Request, w http.ResponseWriter, restore bool) error {
	stage, e := os.MkdirTemp(s.home, ".install-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	if restore {
		if e = s.restore(stage, r.Body); e != nil {
			return e
		}
	} else if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data;") {
		if e = s.prepareUpload(stage, r, w); e != nil {
			return e
		}
	} else {
		var input installRequest
		if e = json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input); e != nil {
			return errors.New("ADMIN")
		}
		input.Host = s.host
		if e = s.prepare(stage, input); e != nil {
			return e
		}
	}
	p, e := loadPlan(stage)
	if e != nil {
		return e
	}
	if p.Host != s.host {
		return errors.New("DOMAIN")
	}
	if _, e = os.Lstat(s.live); !os.IsNotExist(e) {
		return errors.New("INSTALLED")
	}
	if e = os.Rename(stage, s.live); e != nil {
		return e
	}
	if e = s.start(restore); e != nil {
		s.stop()
		// Keep only the latest failed start's bounded diagnostics, never a copy of the credentials.
		for _, name := range []string{"hbbs", "hbbr", "agent", "api", "log"} {
			suffix := ".log"
			if name == "log" {
				suffix = ".txt"
			}
			os.Rename(filepath.Join(s.live, "runtime", name+suffix), filepath.Join(s.home, "failed-"+name+".log"))
		}
		if revert := os.Rename(s.live, stage); revert != nil {
			return revert
		}
		return e
	}
	s.installed = true
	return nil
}
func (s *setupServer) fingerprint(p sitePlan) (string, error) {
	h := sha256.New()
	names := []string{s.exe}
	if p.Mode != "existing" {
		for _, n := range []string{"hbbs", "starry-control-agent", "hbbr"} {
			if n == "hbbr" && p.Mode != "local" {
				continue
			}
			names = append(names, filepath.Join(s.bin, n))
		}
	}
	for _, name := range names {
		f, e := os.Open(name)
		if e != nil {
			return "", errors.New("STARRY_BIN")
		}
		_, e = io.Copy(h, f)
		f.Close()
		if e != nil {
			return "", e
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func checkData(dir string) error {
	db, e := sql.Open("sqlite3", filepath.Join(dir, "data/rustdeskapi.db")+"?mode=rw")
	if e != nil {
		return e
	}
	defer db.Close()
	var result string
	if db.QueryRow("PRAGMA quick_check").Scan(&result) != nil || result != "ok" {
		return errors.New("ARCHIVE")
	}
	var n int
	if db.QueryRow("SELECT COUNT(*) FROM users WHERE role='super_admin'").Scan(&n) != nil || n == 0 {
		return errors.New("ARCHIVE")
	}
	return nil
}
func (s *setupServer) start(migrate bool) (err error) {
	root := s.live
	p, e := loadPlan(root)
	if e != nil {
		return e
	}
	if s.host != p.Host {
		return errors.New("DOMAIN")
	}
	for _, port := range ports(p) {
		if listening(port) {
			return errors.New("PORT")
		}
	}
	for _, file := range []string{"templates", "admin/index.html", "i18n"} {
		if _, e = os.Stat(filepath.Join(s.assets, file)); e != nil {
			return errors.New("ASSETS")
		}
	}
	mark := filepath.Join(root, "state/runtime.sha256")
	current, e := s.fingerprint(p)
	if e != nil {
		return e
	}
	old, e := os.ReadFile(mark)
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	if e = checkData(root); e != nil {
		return e
	}
	if migrate && string(old) != current {
		if e = s.beforeUpgrade(); e != nil {
			return e
		}
	}
	if e = os.MkdirAll(filepath.Join(root, "runtime"), 0700); e != nil {
		return e
	}
	link := filepath.Join(root, "resources")
	if _, e = os.Readlink(link); e == nil {
		if e = os.Remove(link); e != nil {
			return e
		}
	}
	if e = os.Symlink(s.assets, link); e != nil {
		return e
	}
	if p.Mode != "existing" {
		b, e := os.ReadFile(filepath.Join(root, "api/ca.pem"))
		if e != nil {
			return e
		}
		block, _ := pem.Decode(b)
		if block == nil {
			return errors.New("ARCHIVE")
		}
		cert, e := x509.ParseCertificate(block.Bytes)
		if e != nil {
			return e
		}
		if time.Until(cert.NotAfter) < 90*24*time.Hour {
			if e = initSiteKeys(root, p, true); e != nil {
				return e
			}
		}
	}
	if e = renderSite(root, s.assets, p, false); e != nil {
		return e
	}
	if migrate {
		if e = s.migrate(root); e != nil {
			return e
		}
	}
	defer func() {
		if err != nil {
			s.stop()
		}
	}()
	hb := filepath.Join(root, "hbbs")
	if p.Mode != "existing" {
		if e = s.spawn("hbbs", func() *exec.Cmd {
			c := s.child(hb, "hbbs", "--starry-config="+filepath.Join(root, "config/config.yaml"))
			c.Env = append(c.Env, "STARRY_LOCAL_CONTROL_TOKEN_FILE="+filepath.Join(root, "shared/local-control.token"), "STARRY_FLEET_STATE_FILE="+filepath.Join(hb, "fleet-v1.json"), "STARRY_WEBRTC_SIGNAL=true", "RUST_LOG=info")
			return c
		}); e != nil {
			return e
		}
		if p.Mode == "local" {
			if e = s.spawn("hbbr", func() *exec.Cmd {
				c := s.child(hb, "hbbr", "-k", "_")
				c.Env = append(c.Env, "STARRY_RELAY_TELEMETRY_SECRET_FILE="+filepath.Join(root, "relay/telemetry"), "RUST_LOG=info")
				return c
			}); e != nil {
				return e
			}
		}
		if e = s.spawn("agent", func() *exec.Cmd {
			return s.child(root, "starry-control-agent", filepath.Join(root, "agent/agent.yaml"))
		}); e != nil {
			return e
		}
	}
	if e = s.spawn("api", func() *exec.Cmd { c := exec.Command(s.exe, "-c", "api/config.yaml"); c.Dir = root; return c }); e != nil {
		return e
	}
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(150 * time.Millisecond)
		for _, proc := range s.group {
			select {
			case <-proc.done:
				log.Printf("failed to start %s", proc.name)
				return errors.New("START_" + strings.ToUpper(proc.name))
			default:
			}
		}
		ready := true
		for _, port := range ports(p) {
			if !listening(port) {
				ready = false
				break
			}
		}
		if ready {
			client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
			resp, e := client.Get("http://127.0.0.1:21126/dash/")
			if e == nil {
				resp.Body.Close()
				if resp.StatusCode == 200 && strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
					return putFile(mark, []byte(current))
				}
			}
		}
	}
	return errors.New("START")
}
