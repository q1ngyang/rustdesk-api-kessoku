package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestSetupClosesBootstrapOnlyAfterProof(t *testing.T) {
	s := &setupServer{home: t.TempDir()}
	s.live = filepath.Join(s.home, "live")
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	s.initial = l
	secret := "single-use-test-code-123456"
	name := filepath.Join(s.home, ".code")
	if e = putFile(name, []byte(secret)); e != nil {
		t.Fatal(e)
	}
	req := func(origin, proto, code string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://panel.example.org/_setup/open", strings.NewReader(code))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Forwarded-Proto", proto)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	origin := "https://panel.example.org"
	for _, bad := range []*httptest.ResponseRecorder{req(origin, "http", secret), req("https://different.example.org", "https", secret), req(origin, "https", "wrong")} {
		if bad.Code != 403 || s.initial == nil {
			t.Fatal("invalid request closed installation listener")
		}
	}
	old := time.Now().Add(-16 * time.Minute)
	if e = os.Chtimes(name, old, old); e != nil {
		t.Fatal(e)
	}
	if req(origin, "https", secret).Code != 403 {
		t.Fatal("expired code used")
	}
	if e = putFile(name, []byte(secret)); e != nil {
		t.Fatal(e)
	}
	ok := req(origin, "https", secret)
	if ok.Code != 200 || s.initial != nil || s.host != "panel.example.org" {
		t.Fatal(ok.Code, s.host)
	}
	if _, e = l.Accept(); e == nil {
		t.Fatal("listener still open")
	}
	cookies := ok.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("unsafe installation cookie")
	}
	if req(origin, "https", secret).Code != 403 {
		t.Fatal("code reused")
	}
	s.installed = true
	r := httptest.NewRequest("POST", origin+"/_setup/restore", nil)
	r.Header.Set("Origin", origin)
	r.Header.Set("X-Forwarded-Proto", "https")
	r.AddCookie(cookies[0])
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 409 {
		t.Fatal("an existing site must not be replaced")
	}
}

func TestSetupBackupValidation(t *testing.T) {
	for _, tc := range []struct {
		name          string
		link, changed bool
	}{{"../escape", false, false}, {"runtime/uploads", false, false}, {"data/link", true, false}, {"data/test", false, true}} {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		h := zip.FileHeader{Name: tc.name}
		if tc.link {
			h.SetMode(os.ModeSymlink | 0777)
		}
		f, e := z.CreateHeader(&h)
		if e != nil {
			t.Fatal(e)
		}
		f.Write([]byte("test"))
		name := fmt.Sprintf("%x", sha256.Sum256([]byte("test")))
		if tc.changed {
			name = "invalid"
		}
		mf, e := z.Create("manifest.json")
		if e != nil {
			t.Fatal(e)
		}
		if e = json.NewEncoder(mf).Encode(siteManifest{1, map[string]string{tc.name: name}}); e != nil {
			t.Fatal(e)
		}
		if e = z.Close(); e != nil {
			t.Fatal(e)
		}
		dir := t.TempDir()
		s := setupServer{home: dir}
		target := filepath.Join(dir, "restore")
		if e = os.Mkdir(target, 0700); e != nil {
			t.Fatal(e)
		}
		if e = s.restore(target, &b); e == nil {
			t.Fatal(tc)
		}
		if _, e = os.Stat(filepath.Join(dir, "escape")); !os.IsNotExist(e) {
			t.Fatal("unsafe extraction")
		}
	}
}
func TestGuidedCenterVariants(t *testing.T) {
	for _, mode := range []string{"local", "remote", "wss", "existing"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			for _, sub := range []string{"api", "agent", "config", "state", "relay", "shared"} {
				if e := os.Mkdir(filepath.Join(dir, sub), 0700); e != nil {
					t.Fatal(e)
				}
			}
			p := sitePlan{Host: "panel.example.org", Server: "panel.example.org", Relay: "panel.example.org", Mode: mode, Instance: requestID(), PublicKey: base64.StdEncoding.EncodeToString(make([]byte, 32)), GeoDownload: true}
			if mode == "remote" {
				p.Relay = "192.0.2.20"
			}
			if mode == "wss" {
				p.Relay = "relay.example.org"
				p.RelayWSS = true
				p.Mode = "remote"
			}
			if e := initSiteKeys(dir, p, false); e != nil {
				t.Fatal(e)
			}
			if e := renderSite(dir, "/app/resources", p, true); e != nil {
				t.Fatal(e)
			}
			old, e := os.ReadFile(filepath.Join(dir, "api/access.pem"))
			if e != nil {
				t.Fatal(e)
			}
			if e = initSiteKeys(dir, p, true); e != nil {
				t.Fatal(e)
			}
			actual, e := os.ReadFile(filepath.Join(dir, "api/access.pem"))
			if e != nil || !bytes.Equal(old, actual) {
				t.Fatal("renewal changed access signing key")
			}
			path := filepath.Join(dir, "config/config.yaml")
			raw, e := os.ReadFile(path)
			if mode == "existing" {
				if !os.IsNotExist(e) {
					t.Fatal("unexpected local center")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			var cfg map[string]any
			if e = yaml.Unmarshal(raw, &cfg); e != nil {
				t.Fatal(e)
			}
			signal := cfg["websocket_signal"].(map[string]any)
			if signal["enabled"] != (mode != "remote") {
				t.Fatal("incorrect websocket setting")
			}
			if mode != "remote" {
				endpoint := signal["relay_health"].(map[string]any)["endpoints"].([]any)[0].(map[string]any)
				if endpoint["relay"] != p.Relay+":21117" {
					t.Fatal("unmatched relay health probe")
				}
				if mode == "local" && !filepath.IsAbs(endpoint["telemetry_secret_file"].(string)) {
					t.Fatal("relative telemetry file")
				}
			}
			if e = renderSite(dir, "/different/resources", p, false); e != nil {
				t.Fatal(e)
			}
			again, e := os.ReadFile(path)
			if e != nil || !bytes.Equal(raw, again) {
				t.Fatal("restart rewrote editable settings")
			}
		})
	}
}

func TestSetupGatewayForwardsClientAddressToAPI(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s|%s|%s|%s", r.Host, r.Header.Get("X-Forwarded-For"), r.Header.Get("X-Forwarded-Proto"), r.Header.Get("X-Real-IP"))
	}))
	defer api.Close()
	u, err := url.Parse(api.URL)
	if err != nil {
		t.Fatal(err)
	}
	gateway := setupGateway(u)
	for _, tc := range []struct{ remote, proto, chain, want string }{
		{"127.0.0.1:9000", "https", "192.0.2.14", "192.0.2.14|https"},
		{"127.0.0.1:9000", "https", "192.0.2.14, 2001:db8::1", "2001:db8::1|https"},
		{"127.0.0.1:9000", "https", "invalid", "127.0.0.1|https"},
		{"127.0.0.1:9000", "", "192.0.2.14", "127.0.0.1|http"},
		{"192.0.2.55:9010", "https", "192.0.2.14", "192.0.2.55|http"},
	} {
		req := httptest.NewRequest(http.MethodGet, "http://desk.example.test/api/heartbeat", nil)
		req.RemoteAddr = tc.remote
		req.Header.Set("X-Forwarded-For", tc.chain)
		req.Header.Set("X-Forwarded-Proto", tc.proto)
		req.Header.Set("X-Real-IP", "203.0.113.12")
		rec := httptest.NewRecorder()
		gateway.ServeHTTP(rec, req)
		if got := rec.Body.String(); got != "desk.example.test|"+tc.want+"|" {
			t.Fatal(tc, got)
		}
	}
}

func TestSetupEntryMatchesListener(t *testing.T) {
	for _, tc := range []struct {
		host              string
		rescue, installed bool
		want              string
	}{
		{"", false, false, "http://<server-ip>:21114/"},
		{"", true, false, "http://127.0.0.1:21114/"},
		{"desk.example.org", false, false, "https://desk.example.org/_setup/"},
		{"desk.example.org", false, true, "https://desk.example.org/_setup/"},
		{"desk.example.org", true, true, "http://127.0.0.1:21114/dash/"},
	} {
		line := setupEntry(tc.host, tc.rescue, tc.installed)
		if !strings.Contains(line, tc.want) || (strings.HasPrefix(tc.want, "https:") && strings.Contains(line, "21114")) {
			t.Fatalf("%+v: %s", tc, line)
		}
	}
}
