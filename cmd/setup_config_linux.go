package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/service"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/utils"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/examples/combined"
	"gopkg.in/yaml.v3"
)

type sitePlan struct {
	GeoSources  map[string]string `json:"geo_sources,omitempty"`
	GeoDownload bool              `json:"geo_download,omitempty"`
	RelayWSS    bool              `json:"relay_wss,omitempty"`
	Host        string            `json:"host"`
	Server      string            `json:"server"`
	Relay       string            `json:"relay"`
	Mode        string            `json:"mode"`
	PublicKey   string            `json:"public_key"`
	Web         string            `json:"web"`
	Instance    string            `json:"instance"`
	PeerAccess  bool              `json:"peer_access,omitempty"`
	Write       bool              `json:"write"`
}
type installRequest struct {
	sitePlan
	User     string `json:"user"`
	Password string `json:"password"`
}

var dnsPart = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var adminName = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_.-]{2,31}$")

func validSite(host string) bool {
	if !strings.Contains(host, ".") || len(host) > 253 || net.ParseIP(host) != nil {
		return false
	}
	for _, p := range strings.Split(host, ".") {
		if !dnsPart.MatchString(p) {
			return false
		}
	}
	return true
}
func defaultSetupSources() map[string]string {
	return map[string]string{"country": service.DefaultGeoIPCountryURL, "city": service.DefaultGeoIPCityURL, "asn": service.DefaultGeoIPASNURL}
}

func setupSources(p sitePlan) (map[string]string, error) {
	if !p.GeoDownload || p.Mode == "existing" {
		if len(p.GeoSources) > 0 {
			return nil, errors.New("MMDB_URL")
		}
		return nil, nil
	}
	sources := defaultSetupSources()
	if p.GeoSources == nil {
		return sources, nil
	} // existing plans
	if len(p.GeoSources) != len(sources) {
		return nil, errors.New("MMDB_URL")
	}
	for k := range sources {
		s := strings.TrimSpace(p.GeoSources[k])
		u, e := url.Parse(s)
		if e != nil || len(s) > 1024 || !strings.HasPrefix(s, "https://") || u.Hostname() == "" || u.User != nil || u.Fragment != "" || strings.ContainsAny(s, "#\\") || strings.IndexFunc(s, func(r rune) bool { return r <= 32 || r == 127 || r == 0x200b || r == 0xfeff }) >= 0 {
			return nil, errors.New("MMDB_URL")
		}
		if port := u.Port(); port != "" {
			n, err := strconv.Atoi(port)
			if err != nil || n < 1 || n > 65535 {
				return nil, errors.New("MMDB_URL")
			}
		}
		sources[k] = s
	}
	return sources, nil
}

func validateSite(p sitePlan) error {
	if _, err := setupSources(p); err != nil {
		return err
	}
	if !validSite(p.Host) || (p.Web != "" && (!validSite(p.Web) || p.Web == p.Host)) {
		return errors.New("DOMAIN")
	}
	if p.Mode != "local" && p.Mode != "existing" && p.Mode != "remote" {
		return errors.New("MODE")
	}
	for _, name := range []string{p.Server, p.Relay} {
		if !validSite(name) && net.ParseIP(name).To4() == nil {
			return errors.New("SERVER_NAME")
		}
	}
	if p.Mode == "remote" && p.Server != p.Host || p.Mode == "local" && p.Relay != p.Server || p.Mode != "local" && p.Web != "" {
		return errors.New("MODE")
	}
	if v, e := uuid.Parse(p.Instance); e != nil || v.Version() != 7 {
		return errors.New("INSTANCE")
	}
	pub, e := base64.StdEncoding.Strict().DecodeString(p.PublicKey)
	if e != nil || len(pub) != 32 || base64.StdEncoding.EncodeToString(pub) != p.PublicKey {
		return errors.New("PUBLIC_KEY")
	}
	return nil
}
func putFile(name string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(name), ".setting-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), name)
}
func initSiteKeys(dir string, p sitePlan, renew bool) error {
	caPub, caKey, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		return e
	}
	now := time.Now()
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "StarryDesk local CA"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(10, 0, 0)}
	issue := func(c *x509.Certificate, pub ed25519.PublicKey) ([]byte, error) {
		raw, e := x509.CreateCertificate(rand.Reader, c, ca, pub, caKey)
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}), e
	}
	root, e := issue(ca, caPub)
	if e != nil {
		return e
	}
	files := map[string][]byte{"api/ca.pem": root, "agent/ca.pem": root, "shared/local-control.token": []byte(rand.Text() + rand.Text()), "relay/telemetry": []byte(rand.Text() + rand.Text()), "state/instance-id": []byte(p.Instance)}
	for i, name := range []string{"agent/tls.key", "api/tls.key", "api/control.pem", "api/access.pem"} {
		pub, key, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			return e
		}
		b, e := x509.MarshalPKCS8PrivateKey(key)
		if e != nil {
			return e
		}
		files[name] = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: b})
		if i == 2 {
			files["agent/service-jwks.json"] = []byte(fmt.Sprintf(`{"keys":[{"kty":"OKP","crv":"Ed25519","alg":"EdDSA","use":"sig","kid":"local-control","x":"%s"}]}`, base64.RawURLEncoding.EncodeToString(pub)))
		}
		if i > 1 {
			continue
		}
		cert := &x509.Certificate{SerialNumber: big.NewInt(int64(i + 2)), NotBefore: ca.NotBefore, NotAfter: ca.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature}
		if i == 0 {
			cert.DNSNames = []string{"agent.internal"}
			cert.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		} else {
			cert.URIs = []*url.URL{{Scheme: "spiffe", Host: p.Host, Path: "/starry-control"}}
			cert.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		}
		files[filepath.Dir(name)+"/tls.pem"], e = issue(cert, pub)
		if e != nil {
			return e
		}
	}
	for name, b := range files {
		if renew && !strings.Contains(name, "/tls.") && !strings.HasSuffix(name, "/ca.pem") {
			continue
		}
		if e := putFile(filepath.Join(dir, name), b); e != nil {
			return e
		}
	}
	return nil
}
func templateYAML(name string, replace *strings.Replacer) (map[string]any, error) {
	b, e := combined.Templates.ReadFile(name)
	if e != nil {
		return nil, e
	}
	var m map[string]any
	e = yaml.Unmarshal([]byte(replace.Replace(string(b))), &m)
	return m, e
}
func writeYAML(path string, value any) error {
	data, e := yaml.Marshal(value)
	if e != nil {
		return e
	}
	return putFile(path, data)
}

// Generate path-dependent files again on the destination. Never overwrite
// Starry's editable center document when reopening a deployed site.
func renderSite(dir, assets string, p sitePlan, first bool) error {
	if e := validateSite(p); e != nil {
		return e
	}
	web := "disabled"
	if p.Web != "" {
		web = "builtin"
	}
	repl := strings.NewReplacer("api.example.com", p.Host, "rustdesk.example.com", p.Server, "client.example.com", p.Web, "kessoku.example", p.Host, "INSTANCE_UUID", p.Instance, "HBBS_KEY", p.PublicKey, "WEB_MODE", web, "/local/", "./api/")
	api, e := templateYAML("kessoku-config.yaml", repl)
	if e != nil {
		return e
	}
	api["admin"].(map[string]any)["hello-file"] = ""
	gin := api["gin"].(map[string]any)
	gin["api-addr"] = "127.0.0.1:21126"
	gin["trust-proxy"] = "127.0.0.1"
	gin["resources-path"] = assets
	k := api["rustdesk"].(map[string]any)
	k["relay-server"] = p.Relay + ":21117"
	control := api["server-control"].(map[string]any)
	control["read-only"] = !p.Write
	control["log-directory"] = filepath.Join(dir, "runtime")
	logSources := []any{}
	if p.Mode == "existing" {
		control["instances"] = []any{}
	} else {
		control["instances"].([]any)[0].(map[string]any)["fleet-enabled"] = true
		for _, item := range []struct{ id, label, kind string }{{"hbbs", "Starry · hbbs", "starry"}, {"hbbr", "Relay · hbbr", "relay"}, {"agent", "Starry · Agent", "control-agent"}} {
			if item.id == "hbbr" && p.Mode != "local" {
				continue
			}
			logSources = append(logSources, map[string]any{"id": item.id, "label": item.label, "component": item.kind, "instance-id": "local", "file": item.id + ".log"})
		}
		agent, e := templateYAML("agent.yaml", repl)
		if e != nil {
			return e
		}
		agent["fleet_sync_enabled"] = true
		if p.PeerAccess {
			agent["peer_access_enabled"] = true
		}
		agent["instance_id_file"] = filepath.Join(dir, "state/instance-id")
		for section, settings := range map[string]map[string]any{
			"config":        {"path": filepath.Join(dir, "config/config.yaml"), "backup_dir": filepath.Join(dir, "state/config-history"), "write_enabled": p.Write},
			"tls":           {"ca_file": filepath.Join(dir, "agent/ca.pem"), "cert_file": filepath.Join(dir, "agent/tls.pem"), "key_file": filepath.Join(dir, "agent/tls.key")},
			"local_control": {"token_file": filepath.Join(dir, "shared/local-control.token")},
			"service_jwt":   {"jwks_file": filepath.Join(dir, "agent/service-jwks.json")},
		} {
			for k, v := range settings {
				agent[section].(map[string]any)[k] = v
			}
		}
		if e = writeYAML(filepath.Join(dir, "agent/agent.yaml"), agent); e != nil {
			return e
		}
		if !first && p.Mode == "local" {
			if e := rebindTelemetry(dir); e != nil {
				return e
			}
		}
		if first {
			star, e := templateYAML("starry-config.yaml", repl)
			if e != nil {
				return e
			}
			star["relay_servers"] = []string{p.Relay + ":21117"}
			ws := star["websocket_signal"].(map[string]any)
			if p.Web != "" {
				ws["allowed_origins"] = []string{"https://" + p.Web}
			}
			if p.Mode == "local" {
				ep := ws["relay_health"].(map[string]any)["endpoints"].([]any)[0].(map[string]any)
				ep["telemetry_secret_file"] = filepath.Join(dir, "relay/telemetry")
			} else if p.RelayWSS && validSite(p.Relay) {
				ws["relay_health"].(map[string]any)["endpoints"] = []any{map[string]any{"relay": p.Relay + ":21117", "url": "wss://" + p.Relay + "/ws/relay"}}
			} else {
				ws["enabled"] = false
				delete(ws, "relay_health")
			}
			sources, err := setupSources(p)
			if err != nil {
				return err
			}
			if len(sources) > 0 {
				db := star["mmdb"].(map[string]any)
				db["update_on_start"] = true
				for key, src := range sources {
					db[key].(map[string]any)["url"] = src
				}
			}
			if e = writeYAML(filepath.Join(dir, "config/config.yaml"), star); e != nil {
				return e
			}
		}
	}
	control["log-sources"] = logSources
	return writeYAML(filepath.Join(dir, "api/config.yaml"), api)
}
func (s *setupServer) child(dir, name string, args ...string) *exec.Cmd {
	c := exec.Command(filepath.Join(s.bin, name), args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "HOME="+dir, "XDG_CONFIG_HOME="+dir+"/.config")
	return c
}
func (s *setupServer) prepare(dir string, input installRequest) error {
	if !adminName.MatchString(input.User) || len([]rune(input.Password)) < 12 || len(input.Password) > 72 {
		return errors.New("ADMIN")
	}
	p := input.sitePlan
	p.Instance = requestID()
	if p.Mode != "existing" {
		p.Server = p.Host
		if p.Mode == "local" {
			p.Relay = p.Host
		}
	}
	for _, name := range []string{"hbbs", "config", "api", "agent", "state", "shared", "relay", "data", "runtime"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
			return err
		}
	}
	if p.Mode != "existing" {
		cmd := s.child(filepath.Join(dir, "hbbs"), "rustdesk-utils", "init-identity")
		if e := cmd.Run(); e != nil {
			return errors.New("STARRY_BIN")
		}
		b, e := os.ReadFile(filepath.Join(dir, "hbbs/id_ed25519.pub"))
		if e != nil {
			return e
		}
		p.PublicKey = strings.TrimSpace(string(b))
	}
	if e := validateSite(p); e != nil {
		return e
	}
	if e := initSiteKeys(dir, p, false); e != nil {
		return e
	}
	if e := putFile(filepath.Join(dir, "api/id_ed25519.pub"), []byte(p.PublicKey)); e != nil {
		return e
	}
	if e := renderSite(dir, s.assets, p, true); e != nil {
		return e
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	if e := putFile(filepath.Join(dir, "site.json"), b); e != nil {
		return e
	}
	if e := s.migrate(dir); e != nil {
		return e
	}
	db, e := sql.Open("sqlite3", filepath.Join(dir, "data/rustdeskapi.db")+"?mode=rw")
	if e != nil {
		return e
	}
	defer db.Close()
	hash, e := utils.EncryptPassword(input.Password)
	if e != nil {
		return e
	}
	result, e := db.Exec("UPDATE users SET username=?, nickname=?, password=? WHERE username='admin' AND role='super_admin'", input.User, input.User, hash)
	if e != nil {
		return e
	}
	if n, e := result.RowsAffected(); n != 1 || e != nil {
		return errors.New("ADMIN")
	}
	return nil
}
func (s *setupServer) migrate(dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, s.exe, "database", "migrate", "-c", "api/config.yaml", "--json")
	c.Dir = dir
	c.Stdout = os.Stderr
	c.Stderr = os.Stderr
	if e := c.Run(); e != nil {
		return errors.New("MIGRATE")
	}
	return nil
}
func rebindTelemetry(dir string) error {
	path := filepath.Join(dir, "config/config.yaml")
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	var m map[string]any
	if e = yaml.Unmarshal(b, &m); e != nil {
		return e
	}
	ws, _ := m["websocket_signal"].(map[string]any)
	rh, _ := ws["relay_health"].(map[string]any)
	eps, _ := rh["endpoints"].([]any)
	changed := false
	for _, item := range eps {
		ep, _ := item.(map[string]any)
		old, _ := ep["telemetry_secret_file"].(string)
		next := filepath.Join(dir, "relay/telemetry")
		if strings.HasSuffix(old, "/relay/telemetry") && old != next {
			ep["telemetry_secret_file"] = next
			changed = true
		}
	}
	if changed {
		return writeYAML(path, m)
	}
	return nil
}
