package fleet

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleetstats"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type agent struct {
	t               *testing.T
	last            Snapshot
	broken, failWSS bool
}

func (a *agent) SyncFleet(_ context.Context, s Snapshot) (Ack, error) {
	a.last = s
	if a.broken {
		return Ack{}, errors.New("unavailable")
	}
	ack := Ack{CenterID: s.CenterID, Revision: s.Revision, Applied: true, ServerKey: base64.StdEncoding.EncodeToString(make([]byte, 32))}
	for _, n := range s.Members {
		if n.Checking {
			if n.Available {
				a.t.Fatal("unverified member received traffic")
			}
			ack.Probes = append(ack.Probes, Probe{n.ID, n.Generation, []Check{{"native", true, ""}, {"wss", !a.failWSS, "WSS_UNREACHABLE"}}})
		}
	}
	return ack, nil
}
func setup(t *testing.T) (Hub, time.Time, Result, Report, ed25519.PrivateKey) {
	db, e := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")+"?_busy_timeout=5000"), &gorm.Config{})
	require(t, e)
	conn, e := db.DB()
	require(t, e)
	t.Cleanup(func() { conn.Close() })
	require(t, Migrate(db))
	require(t, Migrate(db))
	h := Hub{db, uuid.NewString()}
	at := time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC)
	spec := Spec{Address: "2001:db8::4", WSSURL: "wss://relay.example.org/ws/relay", Settings: Settings{Name: "Tokyo", QuotaBytes: 64}, Features: []string{"native", "wss", "metrics", "drain", "limits", "logs", "service", "upgrade"}}
	o, e := h.Create(at, 23, 0, spec)
	require(t, e)
	if o.Node.Address != "[2001:db8::4]:21117" || len(strings.Split(o.Code, ".")) != 4 {
		t.Fatal("bad registration")
	}
	pub, key, e := ed25519.GenerateKey(nil)
	require(t, e)
	r := Report{CenterID: h.CenterID, NodeID: o.Node.ID, Generation: 1, Counter: 1, Timestamp: at.Unix(), Code: o.Code, Version: "1.1.16-patch-v1.4.0", PublicKey: base64.StdEncoding.EncodeToString(pub), Sample: &fleetstats.Sample{ProcessID: "p", Sequence: 1, Online: true}}
	for _, f := range spec.Features {
		r.Checks = append(r.Checks, Check{Feature: f, OK: true})
	}
	return h, at, o, r, key
}
func rev(t *testing.T, h Hub) uint64 { v, e := h.View(); require(t, e); return v.Revision }
func TestSignedPairRevokeRejoin(t *testing.T) {
	h, at, o, r, key := setup(t)
	b, _ := json.Marshal(r)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(key, append([]byte(Domain), b...)))
	for _, bad := range [][]byte{append(slices.Clone(b), ' '), []byte("{}")} {
		if _, e := Decode(bad, sig, at); e == nil {
			t.Fatal("bad signature")
		}
	}
	if _, e := Decode(b, sig, at.Add(-91*time.Second)); e == nil {
		t.Fatal("clock")
	}
	parsed, e := Decode(b, sig, at)
	require(t, e)
	reply, e := h.Accept(at, parsed)
	require(t, e)
	if reply.State != "checking" || reply.LeaseSeconds != 0 {
		t.Fatal("premature activation")
	}
	if _, e := h.Accept(at, parsed); !errors.Is(e, ErrDenied) {
		t.Fatal("replay")
	}
	a := &agent{t: t}
	require(t, h.Sync(t.Context(), at, a))
	require(t, h.Sync(t.Context(), at, a))
	if len(a.last.Members) != 1 || !a.last.Members[0].Available {
		t.Fatal("expected active")
	}
	r.Code = ""
	r.Counter++
	r.Sample.Sequence++
	r.Sample.RXBytes = 1024
	at = at.Add(20 * time.Second)
	reply, e = h.Accept(at, r)
	require(t, e)
	if reply.LeaseSeconds == 0 {
		t.Fatal("missing lease")
	}
	require(t, h.Sweep(at, true))
	require(t, h.Sweep(at, true))
	v, e := h.View()
	require(t, e)
	data, _ := json.Marshal(v)
	if strings.Contains(string(data), o.Code) || strings.Contains(string(data), o.Node.CodeHash) || strings.Contains(string(data), r.PublicKey) || strings.Count(string(data), `"kind":"quota"`) != 1 {
		t.Fatal("private fields or incorrect quota alert")
	}
	if _, e := h.Action(at, 12, r.NodeID, Action{Revision: 0, Action: "delete"}); !errors.Is(e, ErrConflict) {
		t.Fatal("stale admin")
	}
	require(t, h.Geo(at, 1, v.Revision, []Rule{{Name: "default", Nodes: []string{r.NodeID}, Strategy: "weighted"}}))
	_, e = h.Action(at, 1, r.NodeID, Action{Revision: rev(t, h), Action: "delete"})
	require(t, e)
	r.Counter++
	if _, e = h.Accept(at, r); !errors.Is(e, ErrDenied) {
		t.Fatal("deleted node accepted")
	}
	a.broken = true
	require(t, h.Sync(t.Context(), at, a))
	v, e = h.View()
	require(t, e)
	if v.SyncedRevision == v.Revision || v.SyncError == "" || len(v.Geo) != 0 || len(a.last.Members) != 0 {
		t.Fatal("false confirmation")
	}
	a.broken = false
	require(t, h.Sync(t.Context(), at, a))
	renewed, e := h.Action(at, 1, r.NodeID, Action{Revision: rev(t, h), Action: "repair"})
	require(t, e)
	if renewed.Code == o.Code || renewed.Node.Generation != 2 {
		t.Fatal("generation")
	}
	if _, e = h.Accept(at, r); !errors.Is(e, ErrDenied) {
		t.Fatal("previous identity reused")
	}
	pub, _, _ := ed25519.GenerateKey(nil)
	r.PublicKey = base64.StdEncoding.EncodeToString(pub)
	r.Code = renewed.Code
	r.Generation++
	r.Counter = 1
	r.Sample.RXBytes = 9999
	_, e = h.Accept(at.Add(time.Minute), r)
	require(t, e)
	stats, e := fleetstats.Report(h.DB, r.NodeID, at.Add(2*time.Minute), 1, "UTC", "24h")
	require(t, e)
	if stats.Lifetime.RXBytes != 1024 {
		t.Fatal("traffic included outside pairing", stats.Lifetime)
	}
}
func TestCommandsAndLogs(t *testing.T) {
	h, at, _, r, _ := setup(t)
	a := &agent{t: t}
	_, e := h.Accept(at, r)
	require(t, e)
	r.Code = ""
	r.Sample = nil
	require(t, h.Sync(t.Context(), at, a))
	require(t, h.Sync(t.Context(), at, a))
	if _, e := h.Action(at, 2, r.NodeID, Action{Revision: rev(t, h), Action: "upgrade", Version: "1.4.1"}); !errors.Is(e, ErrInvalid) {
		t.Fatal("upgrade before draining", e)
	}
	for _, action := range []string{"drain", "resume", "limits", "logs", "stop", "start", "restart", "drain", "upgrade", "resume", "maintenance"} {
		until := at.Add(time.Hour)
		cmd, e := h.Action(at, 2, r.NodeID, Action{Revision: rev(t, h), Action: action, Limits: Limits{20, 60, 15}, Version: "1.1.16-patch-v1.4.0", Until: &until})
		require(t, e)
		r.Receipt = nil
		r.Counter++
		reply, e := h.Accept(at, r)
		require(t, e)
		if reply.Command == nil || reply.Command.ID != cmd.Node.Command.ID {
			t.Fatal(action)
		}
		r.Receipt = &Receipt{ID: reply.Command.ID, OK: true, Lines: []string{"info ready", "token=REDACT"}}
		r.Counter++
		_, e = h.Accept(at, r)
		require(t, e)
		n, e := h.Node(r.NodeID)
		require(t, e)
		if n.Command.State != "succeeded" || n.Draining != (action == "drain" || action == "upgrade" || action == "maintenance") {
			t.Fatal(n)
		}
	}
	var l Log
	require(t, h.DB.First(&l).Error)
	if !slices.Equal(l.Lines, []string{"info ready", "[redacted]"}) {
		t.Fatal("logs")
	}
	require(t, h.Sweep(at.Add(2*time.Hour), false))
	n, e := h.Node(r.NodeID)
	require(t, e)
	if n.Draining || n.Online || n.MaxSessions != 20 {
		t.Fatal(n)
	}
	require(t, Prune(h.DB, at.Add(25*time.Hour)))
	var count int64
	require(t, h.DB.Model(&Log{}).Count(&count).Error)
	if count != 0 {
		t.Fatal("log expired")
	}
}
func TestIndependentChecks(t *testing.T) {
	for _, local := range []bool{true, false} {
		h, at, _, r, _ := setup(t)
		if local {
			r.Checks = r.Checks[1:]
		}
		_, e := h.Accept(at, r)
		require(t, e)
		a := &agent{t: t, failWSS: true}
		require(t, h.Sync(t.Context(), at, a))
		n, e := h.Node(r.NodeID)
		require(t, e)
		if n.State != "failed" || n.Checks[0].OK == local || n.Checks[1].OK != local {
			t.Fatal(n.Checks)
		}
	}
}
func TestPairRace(t *testing.T) {
	h, at, o, r, _ := setup(t)
	if _, e := h.Accept(*o.Expires, r); !errors.Is(e, ErrDenied) {
		t.Fatal("expiry")
	}
	var wg sync.WaitGroup
	results := make(chan error, 6)
	for range 6 {
		wg.Go(func() { _, err := h.Accept(at, r); results <- err })
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrDenied) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatal(success)
	}
}
func TestInvalidSettings(t *testing.T) {
	h, at, o, _, _ := setup(t)
	for _, s := range []string{"", "a:0", "x:123456", "https://example.com", "a:b", "0.0.0.0", "bad name", "a:21117/path"} {
		if _, e := address(s); e == nil {
			t.Fatal(s)
		}
	}
	if _, e := h.Create(at, 1, 1, o.Node.Spec); e == nil {
		t.Fatal("duplicate address")
	}
	if e := h.Geo(at, 1, 1, []Rule{{Name: "x", Nodes: []string{o.Node.ID}, Strategy: "quality"}}); e == nil {
		t.Fatal("pending selected")
	}
	require(t, h.Sweep(at.Add(time.Hour), false))
	n, e := h.Node(o.Node.ID)
	require(t, e)
	if n.State != "failed" {
		t.Fatal(n)
	}
}
func TestSerialUpgrade(t *testing.T) {
	h, at, o, r, _ := setup(t)
	a := &agent{t: t}
	_, e := h.Accept(at, r)
	require(t, e)
	r.Code = ""
	s := o.Node.Spec
	s.Address = "standby.test"
	s.WSSURL = "wss://standby.test/ws/relay"
	other, e := h.Create(at, 1, rev(t, h), s)
	require(t, e)
	backup := r
	pub, _, _ := ed25519.GenerateKey(nil)
	backup.PublicKey = base64.StdEncoding.EncodeToString(pub)
	backup.NodeID = other.Node.ID
	backup.Code = other.Code
	_, e = h.Accept(at, backup)
	require(t, e)
	backup.Code = ""
	tick := func() {
		at = at.Add(15 * time.Second)
		require(t, h.Sync(t.Context(), at, a))
		require(t, h.Sweep(at, false))
	}
	tick()
	tick()
	require(t, h.Batch(at, 1, BatchRequest{Revision: rev(t, h), Version: "v1.4.1", Nodes: []string{r.NodeID}}))
	tick()
	// Multiple ticks with a nonempty relay must never issue the upgrade.
	step := func(action string, count int, version string) {
		t.Helper()
		n, e := h.Node(r.NodeID)
		require(t, e)
		if n.Command == nil || n.Command.Action != action || (action == "upgrade" && n.Command.Version != "1.4.1") {
			t.Fatalf("want %s, got %+v", action, n.Command)
		}
		r.Receipt = &Receipt{ID: n.Command.ID, OK: true}
		r.Counter++
		r.Version = version
		r.Sample.Sequence++
		r.Sample.Sessions = count
		_, e = h.Accept(at.Add(time.Second), r)
		require(t, e)
		backup.Counter++
		_, e = h.Accept(at.Add(time.Second), backup)
		require(t, e)
		tick()
	}
	step("drain", 2, "1.4.0")
	step("drain", 1, "1.4.0")
	step("drain", 0, "1.4.0")
	// A late sample from the old process cannot pass even when the
	// requested version happens to be identical.
	step("upgrade", 0, "1.4.1")
	independent := *r.Sample
	independent.ProcessID = "new-process"
	r.Sample = &independent
	step("upgrade", 0, "1.4.1")
	step("resume", 0, "1.4.1")
	step("resume", 0, "1.4.1")
	v, e := h.View()
	require(t, e)
	if v.Rollout.State != "succeeded" {
		t.Fatal(v.Rollout)
	}
}
func TestUpgradeNeedsCompatibleCapacity(t *testing.T) {
	now := time.Now().UTC()
	n := Node{ID: "a", State: "active", Online: true, LastSeen: &now, Spec: Spec{Features: []string{"native", "wss"}}}
	spare := n
	spare.ID = "b"
	spare.Features = []string{"native"}
	if hasSpare([]Node{spare}, &n, nil, now) {
		t.Fatal("missing WSS")
	}
	spare.Features = n.Features
	spare.MaxSessions = 2
	spare.Sample.Sessions = 2
	if hasSpare([]Node{spare}, &n, nil, now) {
		t.Fatal("full")
	}
	spare.Sample.Sessions = 0
	if hasSpare([]Node{spare}, &n, []Rule{{Nodes: []string{"a"}}}, now) {
		t.Fatal("missing GEO coverage")
	}
	if !hasSpare([]Node{spare}, &n, []Rule{{Nodes: []string{"a", "b"}}}, now) {
		t.Fatal("valid standby")
	}
}
func TestLeaseStaleReportsAndReusedKey(t *testing.T) {
	h, now, _, r, _ := setup(t)
	_, e := h.Accept(now, r)
	require(t, e)
	a := &agent{t: t}
	require(t, h.Sync(t.Context(), now, a))
	require(t, h.Sync(t.Context(), now, a))
	require(t, h.Sweep(now.Add(fleetstats.HeartbeatTTL), false))
	r.Code = ""
	r.Counter++
	v, e := h.Accept(now.Add(80*time.Second), r)
	require(t, e)
	n, e := h.Node(r.NodeID)
	require(t, e)
	if n.Online || v.LeaseSeconds != 0 {
		t.Fatal("old sample refreshed admission")
	}
	_, e = h.Action(now, 1, r.NodeID, Action{Revision: rev(t, h), Action: "delete"})
	require(t, e)
	o, e := h.Action(now, 1, r.NodeID, Action{Revision: rev(t, h), Action: "repair"})
	require(t, e)
	r.Code = o.Code
	r.Generation = o.Node.Generation
	if _, e = h.Accept(now, r); !errors.Is(e, ErrInvalid) {
		t.Fatal("previous key accepted")
	}
}

func TestRejectInvisibleOrMalformedAddresses(t *testing.T) {
	for _, addr := range []string{"relay.test\n", "\uFEFFserver.test", "relay\u200B.test", " 10.2.2.3", "203.0.113.301", "203.0.113", "123", "relay:0", "[::]:21117", "relay:90000"} {
		if _, err := address(addr); err == nil {
			t.Errorf("accepted %q", addr)
		}
	}
}
