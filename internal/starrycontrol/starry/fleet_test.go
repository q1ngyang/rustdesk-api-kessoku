package starry

import (
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/config"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFleetMTLSContract(t *testing.T) {
	ca, caKey, pem := newProviderTestCA(t)
	cert := issueProviderTestCertificate(t, ca, caKey, "starry.test", true)
	client := issueProviderTestCertificate(t, ca, caKey, "kessoku.test", false)
	crt, key := writeProviderTestKeyPair(t, client)
	file := filepath.Join(t.TempDir(), "ca.pem")
	if e := os.WriteFile(file, pem, 0600); e != nil {
		t.Fatal(e)
	}
	pub, signer, _ := ed25519.GenerateKey(nil)
	id := uuid.NewString()
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		token, e := jwt.Parse(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), func(*jwt.Token) (any, error) { return pub, nil }, jwt.WithValidMethods([]string{"EdDSA"}), jwt.WithAudience("urn:starry-control:"+id), jwt.WithExpirationRequired())
		if e != nil {
			t.Error(e)
			w.WriteHeader(403)
			return
		}
		claims, ok := parsedClaims(token)
		if !ok || claims["act"] != nil {
			t.Error("missing service metadata")
		}
		if r.URL.Path == "/control/v1/capabilities" && controlClaimsContain(claims, "scope", "starry.control.read") {
			w.Write([]byte(providerCapabilitiesJSON(id, 1)))
			return
		}
		var s fleet.Snapshot
		if r.URL.Path != "/control/v1/fleet:sync" || r.Method != "POST" || !controlClaimsContain(claims, "scope", "starry.fleet.sync") || json.NewDecoder(r.Body).Decode(&s) != nil || s.CenterID != id || s.Revision != 4 {
			t.Error("fleet contract")
			w.WriteHeader(400)
			return
		}
		json.NewEncoder(w).Encode(fleet.Ack{CenterID: id, Revision: s.Revision, Applied: true})
	}))
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(pem)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert.tlsCertificate}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots, MinVersion: tls.VersionTLS13}
	server.StartTLS()
	defer server.Close()
	p, e := NewProvider(config.StarryInstance{ID: "local", Enabled: true, FleetEnabled: true, BaseURL: server.URL, ExpectedInstanceID: id, TLSServerName: "starry.test", CAFile: file, ClientCertFile: crt, ClientKeyFile: key, ControlKeyFile: writeProviderTestPrivateKey(t, signer), ControlKeyID: "test", ControlIssuer: "https://api.example.test", AuthorizedParty: "spiffe://example.test/kessoku.test"}, config.ServerControl{RequestTimeout: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	ack, e := p.SyncFleet(t.Context(), fleet.Snapshot{CenterID: id, Revision: 4})
	if e != nil || ack.Revision != 4 || !ack.Applied {
		t.Fatal(ack, e)
	}
}
