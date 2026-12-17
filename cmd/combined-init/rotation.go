package main

import (
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Keep trust local to this deployment. Never persist a CA private key or
// rotate the HBBS, service JWT, access token or instance identities.
type controlBundle map[string]string

var controlFiles = map[string]int{
	"api/ca.pem": apiUID, "api/tls.pem": apiUID, "api/tls.key": apiUID,
	"agent/ca.pem": agentUID, "agent/tls.pem": agentUID, "agent/tls.key": agentUID,
}

const (
	changeFile  = ".control-change.json"
	backupFile  = ".control-previous.json"
	reloadFile  = ".control-restart"
	renewBefore = 90 * 24 * time.Hour
)

type controlStatus struct {
	CA              string    `json:"ca_sha256"`
	Expires         time.Time `json:"expires_at"`
	Expired         bool      `json:"expired"`
	Due             bool      `json:"renewal_due"`
	RestartRequired bool      `json:"restart_required"`
}

func (b controlBundle) expiry(d domains, now time.Time) (time.Time, error) {
	var zero time.Time
	if len(b) != len(controlFiles) || b["agent/ca.pem"] != b["api/ca.pem"] {
		return zero, errors.New("incomplete or inconsistent control bundle")
	}
	block, tail := pem.Decode([]byte(b["api/ca.pem"]))
	if block == nil || block.Type != "CERTIFICATE" || len(tail) != 0 {
		return zero, errors.New("expected one local control CA")
	}
	root, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !root.IsCA || root.PublicKeyAlgorithm != x509.Ed25519 || root.CheckSignatureFrom(root) != nil || now.Before(root.NotBefore) {
		return zero, errors.New("invalid or not yet valid control CA")
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	end := root.NotAfter
	for _, dir := range []string{"agent", "api"} {
		pair, err := tls.X509KeyPair([]byte(b[dir+"/tls.pem"]), []byte(b[dir+"/tls.key"]))
		if err != nil || len(pair.Certificate) != 1 {
			return zero, fmt.Errorf("invalid %s certificate or key", dir)
		}
		leaf, err := x509.ParseCertificate(pair.Certificate[0])
		if err != nil || leaf.IsCA || leaf.PublicKeyAlgorithm != x509.Ed25519 || now.Before(leaf.NotBefore) {
			return zero, fmt.Errorf("invalid or not yet valid %s certificate", dir)
		}
		if _, ok := pair.PrivateKey.(ed25519.PrivateKey); !ok {
			return zero, errors.New("expected Ed25519 control key")
		}
		// Verify even expired inputs at their common validity start. The
		// caller may replace expired pairs, but must never deploy them.
		opts := x509.VerifyOptions{Roots: roots, CurrentTime: leaf.NotBefore}
		if root.NotBefore.After(opts.CurrentTime) {
			opts.CurrentTime = root.NotBefore
		}
		if dir == "agent" {
			opts.DNSName = "agent.internal"
		} else {
			opts.KeyUsages = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
			if len(leaf.URIs) != 1 || leaf.URIs[0].String() != "spiffe://"+d.API+"/starry-control" {
				return zero, errors.New("unexpected API control identity")
			}
		}
		if _, err := leaf.Verify(opts); err != nil {
			return zero, err
		}
		if leaf.NotAfter.Before(end) {
			end = leaf.NotAfter
		}
	}
	return end, nil
}

type controlChange struct {
	Before, After                 controlBundle
	ManifestBefore, ManifestAfter string
}

func privateRead(path string) (string, error) {
	if !filepath.IsLocal(path) || filepath.Clean(path) != path {
		return "", errors.New("unexpected deployment path")
	}
	for name := path; name != "."; name = filepath.Dir(name) {
		info, err := os.Lstat(name)
		if err != nil {
			return "", err
		}
		if name == path && !info.Mode().IsRegular() || name != path && !info.IsDir() {
			return "", fmt.Errorf("unexpected deployment entry %s", name)
		}
	}
	b, err := os.ReadFile(path)
	return string(b), err
}

// A retry may observe a mix of old and new files. Accept exactly the two
// values recorded in the local journal for the six mTLS files. Every other
// entry must still match the original deployment manifest.
func verifyDeployment(change *controlChange) (controlBundle, map[string]string, error) {
	raw, err := privateRead("manifest.json")
	if err != nil {
		return nil, nil, err
	}
	if change != nil && digest(raw) != change.ManifestBefore && digest(raw) != change.ManifestAfter {
		return nil, nil, errors.New("deployment manifest changed during rotation")
	}
	var manifest map[string]string
	if err := json.Unmarshal([]byte(raw), &manifest); err != nil {
		return nil, nil, err
	}
	files := controlBundle{}
	for path, sum := range manifest {
		value, err := privateRead(path)
		if err != nil {
			return nil, nil, err
		}
		if _, tlsFile := controlFiles[path]; tlsFile {
			files[path] = value
			if change != nil {
				if value != change.Before[path] && value != change.After[path] {
					return nil, nil, fmt.Errorf("unexpected file during rotation: %s", path)
				}
				continue
			}
		}
		if digest(value) != sum {
			return nil, nil, fmt.Errorf("changed deployment file: %s", path)
		}
	}
	if len(files) != len(controlFiles) || manifest["domains.json"] == "" {
		return nil, nil, errors.New("incomplete deployment manifest")
	}
	return files, manifest, nil
}

func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func replace(path, value string, uid int) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".control-tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.WriteString(value); err == nil && os.Geteuid() == 0 {
		err = f.Chown(uid, uid)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	return syncDir(dir)
}

func updatedManifest(m map[string]string, b controlBundle) string {
	for p := range controlFiles {
		m[p] = digest(b[p])
	}
	encoded, _ := json.Marshal(m)
	return string(encoded)
}

func finishChange(d domains, now time.Time) error {
	raw, err := privateRead(changeFile)
	if err != nil {
		return err
	}
	var c controlChange
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return err
	}
	files, manifest, err := verifyDeployment(&c)
	if err != nil {
		return err
	}
	if _, err := c.Before.expiry(d, now); err != nil {
		return err
	}
	end, err := c.After.expiry(d, now)
	if err != nil {
		return err
	}
	if !now.Before(end) {
		return errors.New("refusing expired control bundle")
	}
	if digest(updatedManifest(manifest, c.Before)) != c.ManifestBefore {
		return errors.New("old certificate checksums do not match journal")
	}
	next := updatedManifest(manifest, c.After)
	if digest(next) != c.ManifestAfter {
		return errors.New("new certificate checksums do not match journal")
	}
	backup, _ := json.Marshal(c.Before)
	if err := replace(backupFile, string(backup), 0); err != nil {
		return err
	}
	for p, uid := range controlFiles {
		if files[p] != c.After[p] {
			if err := replace(p, c.After[p], uid); err != nil {
				return err
			}
		}
	}
	if err := replace("manifest.json", next, 0); err != nil {
		return err
	}
	if _, _, err := verifyDeployment(nil); err != nil {
		return err
	}
	if err := replace(reloadFile, digest(c.After["api/ca.pem"]), 0); err != nil {
		return err
	}
	if err := os.Remove(changeFile); err != nil {
		return err
	}
	return syncDir(".")
}

func maintainControl(d domains, action string, now time.Time) (controlStatus, error) {
	var status controlStatus
	if _, err := os.Lstat(changeFile); err == nil {
		if action != "control-renew" {
			return status, errors.New("interrupted control rotation, run control-renew to finish")
		}
		if err := finishChange(d, now); err != nil {
			return status, err
		}
		action = "control-status"
	} else if !os.IsNotExist(err) {
		return status, err
	}
	current, sums, err := verifyDeployment(nil)
	if err != nil {
		return status, err
	}
	end, err := current.expiry(d, now)
	if err != nil {
		return status, err
	}
	status = controlStatus{CA: digest(current["api/ca.pem"]), Expires: end, Expired: !now.Before(end), Due: !end.After(now.Add(renewBefore))}
	if pending, err := privateRead(reloadFile); err == nil {
		if pending != status.CA {
			return status, errors.New("stale reload marker")
		}
		status.RestartRequired = true
	} else if !os.IsNotExist(err) {
		return status, err
	}
	var next controlBundle
	switch action {
	case "control-status":
		return status, nil
	case "control-ack":
		if !status.RestartRequired || os.Getenv("STARRYDESK_RELOADED_CA") != status.CA {
			return status, errors.New("control restart acknowledgment mismatch")
		}
		if err := os.Remove(reloadFile); err != nil {
			return status, err
		}
		status.RestartRequired = false
		return status, syncDir(".")
	case "control-renew", "control-rotate":
		if action == "control-renew" && !status.Due {
			return status, nil
		}
		next = issueControl(d, now)
	case "control-rollback":
		raw, err := privateRead(backupFile)
		if err != nil {
			return status, err
		}
		if err := json.Unmarshal([]byte(raw), &next); err != nil {
			return status, err
		}
	default:
		return status, errors.New("unknown control maintenance command")
	}
	end, err = next.expiry(d, now)
	if err != nil {
		return status, err
	}
	if !now.Before(end) {
		return status, errors.New("previous control bundle has expired")
	}
	before, err := privateRead("manifest.json")
	if err != nil {
		return status, err
	}
	if updatedManifest(sums, current) != before {
		return status, errors.New("expected canonical combined deployment manifest")
	}
	c := controlChange{current, next, digest(before), digest(updatedManifest(sums, next))}
	raw, _ := json.Marshal(c)
	if err := replace(changeFile, string(raw), 0); err != nil {
		return status, err
	}
	if err := finishChange(d, now); err != nil {
		return status, err
	}
	return maintainControl(d, "control-status", now)
}

// Probe from the API container, which has only its own key and CA.
func controlProbe() error {
	dir := "/local"
	if home := os.Getenv("STARRYDESK_HOME"); home != "" {
		dir = filepath.Join(home, "live", "api")
	}
	key, err := tls.LoadX509KeyPair(filepath.Join(dir, "tls.pem"), filepath.Join(dir, "tls.key"))
	if err != nil {
		return err
	}
	ca, err := os.ReadFile(filepath.Join(dir, "ca.pem"))
	if err != nil {
		return err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return errors.New("invalid API trust root")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{
		RootCAs: roots, Certificates: []tls.Certificate{key}, ServerName: "agent.internal", MinVersion: tls.VersionTLS13,
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Get("https://127.0.0.1:21120/health/ready")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Agent not ready: HTTP %d", response.StatusCode)
	}
	fmt.Println(digest(string(ca)))
	return nil
}
