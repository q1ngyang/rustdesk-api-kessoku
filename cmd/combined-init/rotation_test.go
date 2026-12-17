package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func installed(t *testing.T, now time.Time) (domains, controlBundle) {
	t.Helper()
	t.Chdir(t.TempDir())
	d := domains{API: "example.org", ID: "id.example.org"}
	b := issueControl(d, now)
	sums := map[string]string{}
	write := func(p, v string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
		sums[p] = digest(v)
	}
	for p, v := range b {
		write(p, v)
	}
	raw, _ := json.Marshal(d)
	write("domains.json", string(raw))
	write("state/instance-id", "abc")
	write("api/control.pem", "same control key")
	write("config/config.yaml", "original")
	raw, _ = json.Marshal(sums)
	write("manifest.json", string(raw))
	return d, b
}

func maintain(t *testing.T, d domains, action string, now time.Time) controlStatus {
	t.Helper()
	status, err := maintainControl(d, action, now)
	if err != nil {
		t.Fatal(err)
	}
	return status
}

func checkMTLS(t *testing.T, agent, api controlBundle, want bool) {
	t.Helper()
	config := func(b controlBundle, dir string) *tls.Config {
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM([]byte(b[dir+"/ca.pem"])) {
			t.Fatal(dir)
		}
		pair, err := tls.X509KeyPair([]byte(b[dir+"/tls.pem"]), []byte(b[dir+"/tls.key"]))
		if err != nil {
			t.Fatal(err)
		}
		return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}, RootCAs: roots, ClientCAs: roots}
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.TLS.VerifiedChains) == 0 || r.TLS.PeerCertificates[0].URIs[0].String() != "spiffe://example.org/starry-control" {
			w.WriteHeader(403)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.TLS = config(agent, "agent")
	server.TLS.ClientAuth = tls.RequireAndVerifyClientCert
	server.StartTLS()
	defer server.Close()
	client := config(api, "api")
	client.ServerName = "agent.internal"
	transport := &http.Transport{TLSClientConfig: client}
	defer transport.CloseIdleConnections()
	response, err := (&http.Client{Transport: transport, Timeout: 3 * time.Second}).Get(server.URL)
	if err == nil {
		response.Body.Close()
	}
	if ok := err == nil && response.StatusCode == 200; ok != want {
		t.Fatalf("mTLS success=%v, want %v, err %v", ok, want, err)
	}
}

func TestControlRotateHandshakeAndRollback(t *testing.T) {
	now := time.Now()
	d, old := installed(t, now)
	checkMTLS(t, old, old, true)
	status := maintain(t, d, "control-renew", now)
	if status.Due || status.RestartRequired {
		t.Fatal(status)
	}
	rotated := maintain(t, d, "control-rotate", now)
	if !rotated.RestartRequired || rotated.CA == status.CA {
		t.Fatal(rotated)
	}
	next, _, err := verifyDeployment(nil)
	if err != nil {
		t.Fatal(err)
	}
	for path, v := range old {
		if next[path] == v {
			t.Fatalf("%s did not rotate", path)
		}
	}
	checkMTLS(t, next, next, true)
	checkMTLS(t, next, old, false)
	checkMTLS(t, old, next, false)
	if !maintain(t, d, "control-renew", now).RestartRequired {
		t.Fatal("lost restart request")
	}
	t.Setenv("STARRYDESK_RELOADED_CA", status.CA)
	if _, err := maintainControl(d, "control-ack", now); err == nil {
		t.Fatal("accepted stale restart")
	}
	t.Setenv("STARRYDESK_RELOADED_CA", rotated.CA)
	if maintain(t, d, "control-ack", now).RestartRequired {
		t.Fatal("restart still requested")
	}
	restored := maintain(t, d, "control-rollback", now)
	if restored.CA != status.CA || !restored.RestartRequired {
		t.Fatal(restored)
	}
	for p, v := range old {
		if read(p) != v {
			t.Fatalf("rollback mismatch %s", p)
		}
	}
	if read("state/instance-id") != "abc" || read("api/control.pem") != "same control key" {
		t.Fatal("identity changed")
	}
	for _, p := range []string{backupFile, "api/tls.key", "agent/tls.key"} {
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("unexpected permissions on %s", p)
		}
	}
}

func TestRenewDueExpiredAndDrift(t *testing.T) {
	now := time.Now()
	d, _ := installed(t, now.AddDate(-10, 0, 60))
	status := maintain(t, d, "control-status", now)
	if !status.Due || status.Expired {
		t.Fatal(status)
	}
	if changed := maintain(t, d, "control-renew", now); changed.CA == status.CA || changed.Due {
		t.Fatal(changed)
	}
	if err := os.WriteFile("config/config.yaml", []byte("external edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := maintainControl(d, "control-rotate", now); err == nil {
		t.Fatal("allowed manifest drift")
	}
	if exists(changeFile) {
		t.Fatal("unexpected transaction")
	}
	d, _ = installed(t, now.AddDate(-11, 0, 0))
	if !maintain(t, d, "control-status", now).Expired {
		t.Fatal("missed expiry")
	}
	if maintain(t, d, "control-renew", now).Due {
		t.Fatal("did not recover from expiry")
	}
	if _, err := maintainControl(d, "control-rollback", now); err == nil {
		t.Fatal("restored expired bundle")
	}
	if exists(changeFile) {
		t.Fatal("unexpected transaction")
	}
}

func TestInterruptedChange(t *testing.T) {
	now := time.Now()
	d, before := installed(t, now)
	next := issueControl(d, now)
	_, manifest, err := verifyDeployment(nil)
	if err != nil {
		t.Fatal(err)
	}
	journal, _ := json.Marshal(controlChange{before, next, digest(read("manifest.json")), digest(updatedManifest(manifest, next))})
	if err := replace(changeFile, string(journal), 0); err != nil {
		t.Fatal(err)
	}
	if err := replace("api/tls.pem", next["api/tls.pem"], apiUID); err != nil {
		t.Fatal(err)
	}
	if _, err := maintainControl(d, "control-status", now); err == nil {
		t.Fatal("accepted partial rotation")
	}
	if err := replace("agent/tls.key", "unrelated change", agentUID); err != nil {
		t.Fatal(err)
	}
	if _, err := maintainControl(d, "control-renew", now); err == nil {
		t.Fatal("ignored external edit")
	}
	if err := replace("agent/tls.key", before["agent/tls.key"], agentUID); err != nil {
		t.Fatal(err)
	}
	status := maintain(t, d, "control-renew", now)
	if status.CA != digest(next["api/ca.pem"]) || !status.RestartRequired || exists(changeFile) {
		t.Fatal(status)
	}
	checkMTLS(t, next, next, true)
}

func TestCertValidationAndLock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Linux deployment")
	}
	now := time.Now()
	d, b := installed(t, now)
	if _, err := b.expiry(domains{API: "other.example.org"}, now); err == nil {
		t.Fatal("wrong SAN")
	}
	b["agent/tls.key"] = b["api/tls.key"]
	if _, err := b.expiry(d, now); err == nil {
		t.Fatal("mismatched key")
	}
	unlock, err := lockControl()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if release, err := lockControl(); err == nil {
		release()
		t.Fatal("did not serialize rotation")
	}
}
