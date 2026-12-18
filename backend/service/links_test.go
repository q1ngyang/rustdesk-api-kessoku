package service

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ber "github.com/go-asn1-ber/asn1-ber"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/config"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/lib/lock"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func linkedFixture(t *testing.T) *SystemSettingService {
	t.Helper()
	cfg, db, logger, auth, locker, services := Config, DB, Logger, Auth, Lock, AllService
	t.Cleanup(func() { Config, DB, Logger, Auth, Lock, AllService = cfg, db, logger, auth, locker, services })
	g, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sql, _ := g.DB()
	t.Cleanup(func() { sql.Close() })
	if err = g.AutoMigrate(&model.SystemSetting{}, &model.AdminAuditEvent{}, &model.UserTwoFactor{}); err != nil {
		t.Fatal(err)
	}
	c := &config.Config{Auth: config.Auth{Enabled: true}}
	c.TwoFactor.KeyFile = filepath.Join(t.TempDir(), "key")
	c.WebClient.Listen = "127.0.0.1:21122"
	c.Rustdesk.Key = base64.StdEncoding.EncodeToString([]byte(strings.Repeat("p", 32)))
	c.Rustdesk.RelayServer = "relay.example.test:21117"
	c.ServerControl.Instances = []config.StarryInstance{{ID: "primary", Name: "Primary"}}
	New(c, g, logrus.New(), lifecycleAuthManager(t), lock.NewLocal())
	s := AllService.SystemSettingService
	if err = s.Refresh(); err != nil {
		t.Fatal(err)
	}
	return s
}
func inputFor(t *testing.T, s *SystemSettingService, scope string, v any) LinkInput {
	t.Helper()
	st, err := s.Links()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return LinkInput{Scope: scope, Value: data, Revision: st.Revision}
}
func reviewLinks(t *testing.T, s *SystemSettingService, q LinkInput) LinkInput {
	t.Helper()
	result, err := s.ChangeLinks(context.Background(), 1, "", q)
	if err != nil {
		t.Fatal(err)
	}
	if result.Token == "" {
		t.Fatal("missing confirmation")
	}
	q.Confirm = result.Token
	return q
}
func commitLinks(t *testing.T, s *SystemSettingService, q LinkInput) LinkState {
	t.Helper()
	result, err := s.ChangeLinks(context.Background(), 1, "", q)
	if err != nil {
		t.Fatal(err)
	}
	if result.Preview.Revision != q.Revision+1 || result.Preview.Applied != result.Preview.Revision {
		t.Fatal("revision not live")
	}
	return result.Preview
}
func TestLinkedServicesCommitAndRestore(t *testing.T) {
	s := linkedFixture(t)
	input := ClientLinks{Relay: "other.test:21117", Key: Config.Rustdesk.Key, Mode: "builtin", PublicOrigin: "https://web.test", APIOrigin: "https://api.test", Rendezvous: "wss://id.test/ws/id", Relays: map[string]string{"relay": "wss://relay.test/ws/relay"}, WebKey: Config.Rustdesk.Key}
	var web []bool
	fail := false
	s.PrepareWeb = func(w config.WebClient) (func(bool), error) {
		if fail {
			return nil, errors.New("port in use")
		}
		return func(ok bool) {
			if ok {
				web = append(web, w.Enabled())
			}
		}, nil
	}
	q := reviewLinks(t, s, inputFor(t, s, "Client", input))
	if RuntimeConfig(Config).WebClient.Enabled() || len(web) > 0 {
		t.Fatal("preview modified runtime")
	}
	bad := q
	bad.Sample = "changed"
	if _, err := s.ChangeLinks(context.Background(), 1, "", bad); err == nil {
		t.Fatal("changed preview accepted")
	}
	if _, err := s.ChangeLinks(context.Background(), 2, "", q); err == nil {
		t.Fatal("different operator accepted")
	}
	fail = true
	if _, err := s.ChangeLinks(context.Background(), 1, "", q); err == nil {
		t.Fatal("bind failure accepted")
	}
	if saved, _ := s.Links(); saved.Revision != 0 || len(web) != 0 {
		t.Fatal("failed bind persisted")
	}
	fail = false
	current := commitLinks(t, s, q)
	if current.Generation != 1 || len(web) != 1 || !web[0] || Config.WebClient.Enabled() {
		t.Fatal("incorrect listener change")
	}
	if _, err := s.ChangeLinks(context.Background(), 1, "", q); !errors.Is(err, ErrPolicyConflict) {
		t.Fatal("stale update accepted")
	}
	m, _ := s.Get()
	if err := PatchWorkspace(m, map[string]json.RawMessage{"Web": []byte("6789")}, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateContext(context.Background(), 1, "", m); err != nil {
		t.Fatal(err)
	}
	if RuntimeConfig(Config).WebClient.PublicOrigin != input.PublicOrigin || len(web) != 1 {
		t.Fatal("unrelated change replaced services")
	}
	if err := s.Refresh(); err != nil {
		t.Fatal(err)
	}
	q = LinkInput{Scope: "Client", Undo: true, Revision: m.Revision}
	restored := commitLinks(t, s, reviewLinks(t, s, q))
	if restored.Generation != 2 || restored.Client.Mode != "disabled" || len(web) != 2 || web[1] {
		t.Fatal("undo failed")
	}
	if CurrentPolicy(Config).Web != 6789 {
		t.Fatal("undo overwrote independent update")
	}
	for _, change := range []func(*ClientLinks){
		func(c *ClientLinks) { c.Relay = "bad" }, func(c *ClientLinks) { c.Key = "bad" },
		func(c *ClientLinks) { c.PublicOrigin = c.APIOrigin }, func(c *ClientLinks) { c.APIOrigin = "http://bad" },
		func(c *ClientLinks) { c.Mode = "legacy" }, func(c *ClientLinks) { c.Rendezvous = "wss://id.test/ws/relay" },
		func(c *ClientLinks) { c.Relays = nil }, func(c *ClientLinks) { c.WebKey = "bad" },
	} {
		v := input
		change(&v)
		if _, err := s.ChangeLinks(context.Background(), 1, "", inputFor(t, s, "Client", v)); err == nil {
			t.Error("invalid client accepted")
		}
	}
}
func TestLinkedCenterIsolation(t *testing.T) {
	s := linkedFixture(t)
	for _, v := range []CenterLinks{
		{Instances: map[string]CenterSwitch{"foreign": {}}},
		{Instances: map[string]CenterSwitch{"primary": {Fleet: true}}},
		{Instances: map[string]CenterSwitch{"primary": {Enabled: true}}},
	} {
		if _, err := s.ChangeLinks(context.Background(), 1, "", inputFor(t, s, "Centers", v)); err == nil {
			t.Error("invalid instance accepted")
		}
	}
	state, _ := s.Links()
	state.Centers.Hook = true
	q := inputFor(t, s, "Centers", state.Centers)
	q.Secret = "http://plain.test"
	if _, err := s.ChangeLinks(context.Background(), 1, "", q); err == nil {
		t.Fatal("insecure webhook")
	}
	q.Secret = "https://alerts.example.test/private-test-marker"
	refresh := 0
	s.ReloadFleet = func(control *StarryControlService) { refresh++ }
	st := commitLinks(t, s, reviewLinks(t, s, q))
	data, _ := json.Marshal(st)
	m, _ := s.Get()
	if refresh != 1 || strings.Contains(string(data)+m.WorkspaceJSON, "private-test-marker") || RuntimeConfig(Config).ServerControl.FleetWebhook != q.Secret {
		t.Fatal("notification redaction or reload failed")
	}
}
func TestLinkedDirectory(t *testing.T) {
	s := linkedFixture(t)
	Config.Ldap.TlsCaFile = filepath.Join(t.TempDir(), "pending-ca")
	dir := DirectoryLinks{URL: "ldaps://directory.test", BaseDN: "dc=test", BindDN: "cn=reader,dc=test", User: config.LdapUser{BaseDn: "ou=users,dc=test", Username: "uid", Email: "mail", FirstName: "givenName", LastName: "sn", Filter: "(objectClass=person)", EnableAttr: "state", EnableAttrValue: "yes", AllowGroup: "cn=staff,dc=test", AdminGroup: "cn=ops,dc=test", Sync: true}}
	reviewLinks(t, s, inputFor(t, s, "Directory", dir))
	broken := dir
	broken.User.Filter = "("
	if _, err := s.ChangeLinks(context.Background(), 1, "", inputFor(t, s, "Directory", broken)); err == nil {
		t.Fatal("invalid disabled draft")
	}
	dir.Enable = true
	if _, err := s.ChangeLinks(context.Background(), 1, "", inputFor(t, s, "Directory", dir)); err == nil {
		t.Fatal("missing bind password")
	}
	dir.URL = directoryFixture(t, Config.Ldap.TlsCaFile)
	q := inputFor(t, s, "Directory", dir)
	q.Sample = "example"
	q.Secret = "fixture-only"
	preview, e := s.ChangeLinks(context.Background(), 1, "", q)
	if e != nil || !preview.Sample || !preview.Allowed || !preview.Enabled || !preview.Admin {
		t.Fatalf("mapping: %v %+v", e, preview)
	}
	q.Confirm = preview.Token
	state := commitLinks(t, s, q)
	m, _ := s.Get()
	if !state.Directory.Enable || strings.Contains(m.WorkspaceJSON, q.Secret) {
		t.Fatal("invalid directory storage")
	}
	d := RuntimeConfig(Config).Ldap
	if d.BindPassword != q.Secret || d.User != dir.User {
		t.Fatal("wrong settings")
	}
	dir.URL = "ldaps://other.invalid"
	if _, err := s.ChangeLinks(context.Background(), 1, "", inputFor(t, s, "Directory", dir)); err == nil || err.Error() != "LinkBind" {
		t.Fatal("bind password transferred to another origin")
	}
}

// Serve a minimal local LDAPS directory. No user database or external
// provider is required to exercise certificate verification and search.
func directoryFixture(t *testing.T, ca string) string {
	t.Helper()
	tmp := httptest.NewTLSServer(nil)
	cert := tmp.TLS.Certificates[0]
	tmp.Close()
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), 0600); err != nil {
		t.Fatal(err)
	}
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(6 * time.Second))
				str := func(v string) *ber.Packet {
					return ber.NewString(ber.ClassUniversal, ber.TypePrimitive, ber.TagOctetString, v, "")
				}
				for {
					msg, e := ber.ReadPacket(conn)
					if e != nil || len(msg.Children) < 2 {
						return
					}
					send := func(body *ber.Packet) {
						reply := ber.NewSequence("")
						reply.AppendChild(msg.Children[0])
						reply.AppendChild(body)
						conn.Write(reply.Bytes())
					}
					op := msg.Children[1].Tag
					if op == 3 {
						entry := ber.Encode(ber.ClassApplication, ber.TypeConstructed, 4, nil, "")
						entry.AppendChild(str("uid=example,ou=users,dc=test"))
						fields := ber.NewSequence("")
						for k, v := range map[string]string{"uid": "example", "state": "yes", "memberOf": "cn=ops,dc=test", "mail": "example@example.test"} {
							attr := ber.NewSequence("")
							attr.AppendChild(str(k))
							vals := ber.Encode(ber.ClassUniversal, ber.TypeConstructed, ber.TagSet, nil, "")
							vals.AppendChild(str(v))
							attr.AppendChild(vals)
							fields.AppendChild(attr)
						}
						entry.AppendChild(fields)
						send(entry)
					} else if op != 0 {
						return
					}
					tag := ber.Tag(1)
					if op == 3 {
						tag = 5
					}
					result := ber.Encode(ber.ClassApplication, ber.TypeConstructed, tag, nil, "")
					result.AppendChild(ber.NewInteger(ber.ClassUniversal, ber.TypePrimitive, ber.TagEnumerated, 0, ""))
					result.AppendChild(str(""))
					result.AppendChild(str(""))
					send(result)
				}
			}()
		}
	}()
	return "ldaps://" + listener.Addr().String()
}

func TestLinkedInactiveAndReviewBoundaries(t *testing.T) {
	s := linkedFixture(t)
	state, _ := s.Links()
	for _, u := range []string{"ws://id.example.test/ws/id", "wss://id.example.test:70000/ws/id", "wss://id.example.test:0/ws/id"} {
		v := state.Client
		v.Mode = "disabled"
		v.Rendezvous = u
		if _, err := s.ChangeLinks(context.Background(), 1, "", inputFor(t, s, "Client", v)); err == nil {
			t.Fatal("invalid inactive endpoint accepted")
		}
	}
	centers := state.Centers
	centers.Hook = true
	q := inputFor(t, s, "Centers", centers)
	q.Secret = "https://notify.example.test:65536/path"
	if _, err := s.ChangeLinks(context.Background(), 1, "", q); err == nil {
		t.Fatal("out of range port accepted")
	}
	q.Secret = "https://notify.example.test/path"
	preview := reviewLinks(t, s, q)
	if _, err := os.Stat(Config.TwoFactor.KeyFile); !os.IsNotExist(err) {
		t.Fatal("preview touched storage")
	}
	expired := q
	expired.Confirm = linkToken(q, 1, time.Now().Unix()-310)
	if _, err := s.ChangeLinks(context.Background(), 1, "", expired); err == nil {
		t.Fatal("expired change applied")
	}
	commitLinks(t, s, preview)
	centers.Hook = false
	commitLinks(t, s, reviewLinks(t, s, inputFor(t, s, "Centers", centers)))
	if err := os.Rename(Config.TwoFactor.KeyFile, Config.TwoFactor.KeyFile+".saved"); err != nil {
		t.Fatal(err)
	}
	if _, err := storageKey(Config.TwoFactor.KeyFile, true); err == nil {
		t.Fatal("lost key silently replaced when only previous version needs it")
	}
}
