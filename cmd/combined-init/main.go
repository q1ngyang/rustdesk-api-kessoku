// Command combined-init prepares a single-host deployment before the API starts.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

const apiUID = 65534
const agentUID = 65532

type domains struct{ API, ID, Web string }

var label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func (d domains) validate() error {
	seen := map[string]bool{}
	for i, v := range []string{d.API, d.ID, d.Web} {
		if i == 2 && v == "" {
			continue
		}
		if seen[v] || len(v) > 253 || !strings.Contains(v, ".") {
			return errors.New("supply distinct lowercase DNS names")
		}
		seen[v] = true
		for _, part := range strings.Split(v, ".") {
			if !label.MatchString(part) {
				return errors.New("invalid DNS label")
			}
		}
	}
	return nil
}
func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func read(p string) string   { b, e := os.ReadFile(p); must(e); return string(b) }
func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func save(p, s string, uid int) {
	f, e := os.CreateTemp(filepath.Dir(p), ".new-")
	must(e)
	_, e = f.WriteString(s)
	must(e)
	must(f.Chown(uid, uid))
	must(f.Sync())
	must(f.Close())
	must(os.Link(f.Name(), p))
	must(os.Remove(f.Name()))
}
func exists(p string) bool {
	st, e := os.Lstat(p)
	if os.IsNotExist(e) {
		return false
	}
	must(e)
	if st.Mode()&os.ModeSymlink != 0 {
		log.Fatal("unexpected link: ", p)
	}
	return true
}
func secret() string {
	var b [32]byte
	_, e := rand.Read(b[:])
	must(e)
	return hex.EncodeToString(b[:])
}
func private(k any) string {
	der, e := x509.MarshalPKCS8PrivateKey(k)
	must(e)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}
func issueControl(d domains, now time.Time) controlBundle {
	files := controlBundle{}
	caPub, caKey, e := ed25519.GenerateKey(rand.Reader)
	must(e)
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Local control CA"}, NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(10, 0, 0), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	issue := func(t *x509.Certificate, pub ed25519.PublicKey) string {
		b, e := x509.CreateCertificate(rand.Reader, t, ca, pub, caKey)
		must(e)
		return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: b}))
	}
	root := issue(ca, caPub)
	for i, dir := range []string{"agent", "api"} {
		pub, key, e := ed25519.GenerateKey(rand.Reader)
		must(e)
		cert := &x509.Certificate{SerialNumber: big.NewInt(int64(i + 2)), NotBefore: ca.NotBefore, NotAfter: ca.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature}
		if i == 0 {
			cert.DNSNames = []string{"agent.internal"}
			cert.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		} else {
			cert.URIs = []*url.URL{{Scheme: "spiffe", Host: d.API, Path: "/starry-control"}}
			cert.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		}
		files[dir+"/ca.pem"] = root
		files[dir+"/tls.pem"] = issue(cert, pub)
		files[dir+"/tls.key"] = private(key)
	}

	return files
}

func identity(d domains) {
	b := issueControl(d, time.Now())
	_, err := b.expiry(d, time.Now())
	must(err)
	for p, uid := range controlFiles {
		save(p, b[p], uid)
	}
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	must(e)
	save("api/control.pem", private(key), apiUID)
	save("agent/service-jwks.json", fmt.Sprintf(`{"keys":[{"kty":"OKP","crv":"Ed25519","alg":"EdDSA","use":"sig","kid":"local-control","x":"%s"}]}`, base64.RawURLEncoding.EncodeToString(pub)), agentUID)
	_, access, e := ed25519.GenerateKey(rand.Reader)
	must(e)
	save("api/access.pem", private(access), apiUID)
	save("shared/local-control.token", secret(), agentUID)
	save("relay/telemetry", secret(), 0)
	save("state/instance-id", uuid.Must(uuid.NewV7()).String(), agentUID)
}
func prepare(d domains) {
	input, e := json.Marshal(d)
	must(e)
	if exists("live") {
		must(os.Chdir("live"))
		unlock, err := lockControl()
		must(err)
		defer unlock()
		if exists(changeFile) {
			log.Fatal("interrupted control rotation, run maintain-control.sh renew")
		}
		if read("domains.json") != string(input) {
			log.Fatal("domain inputs changed; review existing configuration before migration")
		}
		var sums map[string]string
		must(json.Unmarshal([]byte(read("manifest.json")), &sums))
		for p, h := range sums {
			if !exists(p) || digest(read(p)) != h {
				log.Fatal("missing or changed deployment file: ", p)
			}
		}
		// Also verify the mTLS identities and key pairs after the original
		// deployment manifest has passed. Startup never edits the manifest.
		status, err := maintainControl(d, "control-status", time.Now())
		must(err)
		if status.Expired {
			log.Fatal("internal control certificates expired, run maintain-control.sh renew before startup")
		}
		if status.Due || status.RestartRequired {
			log.Print("internal certificate maintenance due, run maintain-control.sh")
		}
		if exists("bound") {
			for _, p := range []string{"hbbs/id_ed25519", "hbbs/id_ed25519.pub", "api/config.yaml", "api/id_ed25519.pub"} {
				if !exists(p) || read(p) == "" {
					log.Fatal("restore matched backup: ", p)
				}
			}
			if read("bound") != digest(read("api/config.yaml")+read("api/id_ed25519.pub")) || strings.TrimSpace(read("hbbs/id_ed25519.pub")) != read("api/id_ed25519.pub") {
				log.Fatal("API configuration or identity drift")
			}
		}
		if exists("installed") {
			for _, p := range []string{"data/rustdeskapi.db", "data/totp.key"} {
				st, e := os.Stat(p)
				must(e)
				if st.Size() == 0 {
					log.Fatal("restore matched backup: ", p)
				}
			}
		}
		return
	}
	entries, e := os.ReadDir(".")
	must(e)
	for _, v := range entries {
		if !strings.HasPrefix(v.Name(), ".prepare-") {
			log.Fatal("non-empty unrecognized deployment root; preserve and inspect")
		}
	}
	stage, e := os.MkdirTemp(".", ".prepare-")
	must(e)
	must(os.Chdir(stage))
	for dir, uid := range map[string]int{"data": apiUID, "api": apiUID, "agent": agentUID, "state": agentUID, "config": agentUID, "shared": agentUID, "hbbs": 0, "relay": 0} {
		must(os.Mkdir(dir, 0700))
		must(os.Chown(dir, uid, uid))
	}
	identity(d)
	save("domains.json", string(input), 0)
	origins := "[]"
	if d.Web != "" {
		origins = "[https://" + d.Web + "]"
	}
	save("config/config.yaml", strings.NewReplacer("rustdesk.example.com", d.ID, "allowed_origins: []", "allowed_origins: "+origins).Replace(read("/templates/starry-config.yaml")), agentUID)
	save("agent/agent.yaml", strings.ReplaceAll(read("/templates/agent.yaml"), "kessoku.example", d.API), agentUID)
	sums := map[string]string{}
	must(filepath.Walk(".", func(p string, info os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if info.Mode().IsRegular() {
			sums[p] = digest(read(p))
		}
		return nil
	}))
	b, e := json.Marshal(sums)
	must(e)
	save("manifest.json", string(b), 0)
	must(os.Chdir(".."))
	must(os.Rename(stage, "live"))
}
func bind(d domains) {
	must(os.Chdir("live"))
	pub := strings.TrimSpace(read("hbbs/id_ed25519.pub"))
	key, e := base64.StdEncoding.DecodeString(pub)
	must(e)
	if len(key) != ed25519.PublicKeySize {
		log.Fatal("invalid HBBS public identity")
	}
	if exists("bound") {
		if read("api/id_ed25519.pub") != pub {
			log.Fatal("changed HBBS identity")
		}
		return
	}
	mode := "disabled"
	if d.Web != "" {
		mode = "builtin"
	}
	cfg := strings.NewReplacer("api.example.com", d.API, "rustdesk.example.com", d.ID, "client.example.com", d.Web, "INSTANCE_UUID", strings.TrimSpace(read("state/instance-id")), "HBBS_KEY", pub, "WEB_MODE", mode).Replace(read("/templates/kessoku-config.yaml"))
	for path, body := range map[string]string{"api/config.yaml": cfg, "api/id_ed25519.pub": pub} {
		if !exists(path) {
			save(path, body, apiUID)
		} else if read(path) != body {
			log.Fatal("interrupted setup has different inputs: ", path)
		}
	}
	save("bound", digest(cfg+pub), 0)
}
func main() {
	if len(os.Args) != 2 {
		log.Fatal("expected prepare, bind, installed, api-ready or control-{status,renew,rotate,rollback,probe,ack}")
	}
	if os.Args[1] == "api-ready" {
		for _, path := range []string{"data/totp.key", "data/rustdeskapi.db"} {
			info, err := os.Stat(path)
			must(err)
			if info.Size() == 0 {
				log.Fatal("empty: ", path)
			}
		}
		conn, err := net.DialTimeout("tcp", "127.0.0.1:21114", time.Second)
		must(err)
		conn.Close()
		return
	}
	if os.Args[1] == "control-probe" {
		must(controlProbe())
		return
	}
	root := os.Getenv("STARRYDESK_HOME")
	if root == "" {
		root = "/deployment"
	}
	must(os.Chdir(root))
	if strings.HasPrefix(os.Args[1], "control-") {
		if !exists("live") {
			log.Fatal("missing live deployment")
		}
		must(os.Chdir("live"))
		unlock, err := lockControl()
		must(err)
		defer unlock()
		var d domains
		must(json.Unmarshal([]byte(read("domains.json")), &d))
		must(d.validate())
		if api := os.Getenv("STARRYDESK_API_DOMAIN"); api != "" && api != d.API {
			log.Fatal("API domain changed")
		}
		status, err := maintainControl(d, os.Args[1], time.Now())
		must(err)
		must(json.NewEncoder(os.Stdout).Encode(status))
		return
	}
	d := domains{os.Getenv("STARRYDESK_API_DOMAIN"), os.Getenv("STARRYDESK_HBBS_DOMAIN"), os.Getenv("STARRYDESK_WEB_DOMAIN")}
	must(d.validate())
	switch os.Args[1] {
	case "prepare":
		prepare(d)
	case "bind":
		bind(d)
	case "installed":
		must(os.Chdir("live"))
		for _, p := range []string{"data/rustdeskapi.db", "data/totp.key"} {
			st, e := os.Stat(p)
			must(e)
			if st.Size() == 0 {
				log.Fatal("empty: ", p)
			}
		}
		if !exists("installed") {
			save("installed", "1", 0)
		}
	default:
		log.Fatal("unknown installation phase")
	}
}
