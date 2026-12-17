package fleet

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleetstats"
)

func opsReport(t *testing.T, backend string) (Hub, time.Time, Report, ed25519.PrivateKey) {
	t.Helper()
	h, at, _, r, key := setup(t)
	r.offer = true
	_, err := h.Accept(at, r)
	require(t, err)
	require(t, h.Sync(t.Context(), at, &agent{t: t}))
	r.Code = ""
	r.Checks = nil
	r.Counter++
	r.Sample.Sequence++
	r.Operations = &Operations{Software: fleetstats.Software{Backend: backend, SupervisorVersion: r.Version, WorkerVersion: r.Version, ProcessID: r.Sample.ProcessID, Selected: "installed", Recovery: "NONE"}}
	return h, at, r, key
}

func TestOperationsNegotiationAndIdentity(t *testing.T) {
	h, at, r, key := opsReport(t, "approved_worker")
	makeBody := func() []byte {
		b, err := json.Marshal(struct {
			Report
			Operations *Operations `json:"operations"`
		}{r, r.Operations})
		require(t, err)
		return b
	}
	sign := func(domain string, body []byte) string {
		return base64.StdEncoding.EncodeToString(ed25519.Sign(key, append([]byte(domain), body...)))
	}
	b := makeBody()
	for _, bad := range []struct {
		domain     string
		v2, header bool
	}{
		{Domain, true, true}, {DomainV2, true, false}, {Domain, false, true},
	} {
		if _, err := DecodeReport(b, sign(bad.domain, b), at, bad.v2, bad.header); err == nil {
			t.Fatal("unexpected protocol accepted", bad)
		}
	}
	decoded, err := DecodeReport(b, sign(DomainV2, b), at, true, true)
	require(t, err)
	n, err := h.Node(r.NodeID)
	require(t, err)
	if n.upgradeable(at) || n.Sample.Software.Backend != "negotiating" {
		t.Fatal("upgrade during negotiation")
	}
	_, err = h.Accept(at, decoded)
	require(t, err)
	n, err = h.Node(r.NodeID)
	require(t, err)
	if !n.upgradeable(at) || n.Sample.Software.WorkerVersion != r.Version {
		t.Fatal("missing negotiated software")
	}
	r.Operations.ProcessID = "unrelated"
	b = makeBody()
	if _, err = DecodeReport(b, sign(DomainV2, b), at, true, true); err == nil {
		t.Fatal("process mismatch")
	}
	r.Operations.ProcessID = r.Sample.ProcessID
	r.Sample.Software = &r.Operations.Software
	b = makeBody()
	if _, err = DecodeReport(b, sign(DomainV2, b), at, true, true); err == nil {
		t.Fatal("software must come from operations")
	}
	r.Sample.Software = nil
	r.Counter++
	r.Version = "9.0.0"
	r.Operations.WorkerVersion = r.Version
	_, err = h.Accept(at.Add(time.Second), r)
	require(t, err)
	stale, err := h.Node(r.NodeID)
	require(t, err)
	if stale.Version != n.Version || !stale.LastSeen.Equal(*n.LastSeen) {
		t.Fatal("duplicate sample rewrote version or time")
	}
}

func TestOperationsCheckWireAndDeadline(t *testing.T) {
	h, at, r, _ := opsReport(t, "approved_worker")
	_, err := h.Accept(at, r)
	require(t, err)
	require(t, h.Batch(at, 8, BatchRequest{Revision: rev(t, h), Nodes: []string{r.NodeID}, Version: "v1.4.1"}))
	n, err := h.Node(r.NodeID)
	require(t, err)
	cmd := n.Command
	if cmd.Action != "upgrade_check" || cmd.Process != n.Sample.ProcessID || n.Draining {
		t.Fatal(cmd)
	}
	if cmd.wire(&n, Report{}, at) != nil {
		t.Fatal("v2 action passed to v1")
	}
	w := cmd.wire(&n, r, at)
	b, err := json.Marshal(w)
	require(t, err)
	var fields map[string]any
	require(t, json.Unmarshal(b, &fields))
	if len(fields) != 5 || fields["action"] != "upgrade_check" || fields["version"] != "1.4.1" || fields["id"] != cmd.ID || fields["state"] != "pending" || fields["expires_at"] == nil {
		t.Fatal(string(b))
	}
	d := &OperationReceipt{ID: cmd.ID, Generation: r.Generation, Action: cmd.Action, Before: cmd.Process, After: cmd.Process, Version: cmd.Version}
	r.Operations.Receipt = d
	c := change{now: at}
	for _, delta := range []int64{-1, 0, 61, 3600} {
		d.ValidUntil = at.Unix() + delta
		if c.receiptError(&n, cmd, r) != "CHECK_REQUIRED" {
			t.Fatal(delta)
		}
	}
	d.ValidUntil = at.Unix() + 60
	d.Generation++
	if c.receiptError(&n, cmd, r) != "RECEIPT_MISMATCH" {
		t.Fatal("other generation")
	}
	d.Generation--
	if c.receiptError(&n, cmd, r) != "" {
		t.Fatal("valid check")
	}
	cmd.Action = "upgrade"
	if cmd.wire(&n, r, at) != nil {
		t.Fatal("not drained")
	}
	n.Draining = true
	if cmd.wire(&n, r, at) == nil || cmd.wire(&n, r, at.Add(time.Minute)) != nil {
		t.Fatal("expiry")
	}
	n.Sample.Sessions = 1
	if cmd.wire(&n, r, at) != nil {
		t.Fatal("session still open")
	}
	n.Sample.Sessions = 0
	n.Sample.ProcessID = "other"
	if cmd.wire(&n, r, at) != nil {
		t.Fatal("different process")
	}
}

func TestOperationsAdmissionProof(t *testing.T) {
	at := time.Now().UTC()
	s := Snapshot{CenterID: "test", Revision: 7, Members: []Member{{ID: "one", Generation: 3, Address: "example.org:1234", Available: true, WSSURL: "wss://example.org/ws/relay"}}}
	yes, no := true, false
	good := OperationsRelay{Node: "one", Generation: 3, Address: "example.org:1234", Source: "fleet", Observed: at, Eligible: []string{"native", "wss"}, Admission: &yes}
	v := OperationsInventory{CenterID: s.CenterID, Revision: s.Revision, Relays: []OperationsRelay{good}}
	ready := func() bool { return v.ready(s, "one", at.Add(-time.Minute), at) }
	if !ready() {
		t.Fatal("valid observation")
	}
	for _, bad := range []func(*OperationsRelay){
		func(r *OperationsRelay) { r.Generation-- }, func(r *OperationsRelay) { r.Address = "example.org:4321" },
		func(r *OperationsRelay) { r.Node = "other" }, func(r *OperationsRelay) { r.Observed = at.Add(-46 * time.Second) },
		func(r *OperationsRelay) { r.Eligible = []string{"native"} }, func(r *OperationsRelay) { r.Admission = &no },
		func(r *OperationsRelay) { r.Admission = nil }, func(r *OperationsRelay) { r.Source = "static" },
	} {
		v.Relays[0] = good
		bad(&v.Relays[0])
		if ready() {
			t.Fatal(v.Relays[0])
		}
	}
	v.Relays = []OperationsRelay{good, good}
	if ready() {
		t.Fatal("duplicate")
	}
	v.Relays = v.Relays[:1]
	v.Revision--
	if ready() {
		t.Fatal("old revision")
	}
}

func TestImageStatusOnlyForExternalRelay(t *testing.T) {
	h, at, r, _ := opsReport(t, "external_image")
	_, err := h.Accept(at, r)
	require(t, err)
	n, err := h.Node(r.NodeID)
	require(t, err)
	if n.upgradeable(at) {
		t.Fatal("external backend allowed")
	}
	if _, err := ReadImageStatus(h.DB, r.NodeID, at); err == nil {
		t.Fatal("conflicting owners")
	}
	n.Features = []string{"native", "metrics", "drain"}
	n.Draining = true
	require(t, h.DB.Save(&n).Error)
	require(t, h.Sync(t.Context(), at, &agent{t: t}))
	info, err := ReadImageStatus(h.DB, n.ID, at)
	require(t, err)
	b, err := json.Marshal(info)
	require(t, err)
	if !info.Current || !info.Drained || info.Spare || info.Identity != digest(n.PublicKey) || strings.Contains(string(b), n.PublicKey) {
		t.Fatal("wrong status")
	}
	expired, err := ReadImageStatus(h.DB, n.ID, at.Add(2*time.Minute))
	require(t, err)
	if expired.Current {
		t.Fatal("expired status")
	}
}

// A normal external-image stop can publish one final reading from the
// outgoing worker. Retries after a lost reply must not count it twice.
func TestFinalExternalImageReading(t *testing.T) {
	h, at, r, key := opsReport(t, "external_image")
	send := func(process, version string, seq, rx, tx uint64, drain bool) {
		t.Helper()
		at = at.Add(time.Second)
		r.Timestamp = at.Unix()
		r.Counter++
		r.Sample.ProcessID = process
		r.Sample.Sequence = seq
		r.Sample.RXBytes = rx
		r.Sample.TXBytes = tx
		r.Version = version
		r.Operations.WorkerVersion = version
		r.Operations.ProcessID = process
		r.Draining = &drain
		body, err := json.Marshal(struct {
			Report
			Operations *Operations `json:"operations"`
		}{r, r.Operations})
		require(t, err)
		sig := base64.StdEncoding.EncodeToString(ed25519.Sign(key, append([]byte(DomainV2), body...)))
		decoded, err := DecodeReport(body, sig, at, true, true)
		require(t, err)
		reply, err := h.Accept(at, decoded)
		require(t, err)
		if drain && process == "p" && seq == 3 && reply.LeaseSeconds > 0 {
			t.Fatal("closing reading granted a lease")
		}
	}
	send("p", "1.4.0", 2, 4096, 700, false)
	send("p", "1.4.0", 3, 4096+360536, 770, true)
	send("p", "1.4.0", 3, 4096+360536, 770, true)
	send("next", "1.4.1", 1, 14, 8, false)
	send("p", "1.4.0", 4, 500000, 2000, true)
	send("next", "1.4.1", 2, 40, 23, false)
	n, err := h.Node(r.NodeID)
	require(t, err)
	if n.Version != "1.4.1" || n.Draining || n.Sample.ProcessID != "next" {
		t.Fatal("old reading replaced the current worker")
	}
	end := at.Add(time.Second)
	bill, err := fleetstats.Current(h.DB, n.ID, end, 1, "UTC")
	require(t, err)
	recent, err := fleetstats.Last30DaysBatch(h.DB, []string{n.ID}, end)
	require(t, err)
	for _, got := range []fleetstats.Traffic{bill, recent[n.ID]} {
		if got.RXBytes != 4096+360536+40 || got.TXBytes != 770+23 {
			t.Fatalf("unbalanced counters: %+v", got)
		}
	}
}

func TestOperationsNoRestoreOnUnprovenRollback(t *testing.T) {
	h, at, r, _ := opsReport(t, "approved_worker")
	_, err := h.Accept(at, r)
	require(t, err)
	n, err := h.Node(r.NodeID)
	require(t, err)
	n.Draining = true
	require(t, h.DB.Save(&n).Error)
	_, err = h.Action(at, 8, n.ID, Action{Revision: rev(t, h), Action: "upgrade", Version: "1.4.1"})
	require(t, err)
	n, err = h.Node(n.ID)
	require(t, err)
	if n.Command.Action != "upgrade_check" {
		t.Fatal(n.Command)
	}
	r.Receipt = &Receipt{ID: n.Command.ID, OK: true}
	r.Operations.Receipt = &OperationReceipt{ID: n.Command.ID, Generation: n.Generation, Action: "upgrade_check", Version: "1.4.1", Before: "p", After: "p", ValidUntil: at.Unix() + 60}
	r.Sample.Sequence++
	r.Counter++
	reply, err := h.Accept(at.Add(time.Second), r)
	require(t, err)
	if reply.Command == nil || reply.Command.Action != "upgrade" || reply.Command.ID == n.Command.ID {
		t.Fatal("no separate upgrade after preflight")
	}
	r.Receipt = &Receipt{ID: reply.Command.ID, Reason: "WORKER_ROLLED_BACK"}
	r.Operations.Receipt = &OperationReceipt{ID: reply.Command.ID, Generation: n.Generation, Action: "upgrade", Version: "1.4.1", Before: "p", After: "p"}
	r.Sample.Sequence++
	r.Counter++
	_, err = h.Accept(at.Add(2*time.Second), r)
	require(t, err)
	n, err = h.Node(n.ID)
	require(t, err)
	if !n.Draining || n.Command.RollbackVerified || n.Command.State != "failed" {
		t.Fatal("unproven recovery")
	}
}
