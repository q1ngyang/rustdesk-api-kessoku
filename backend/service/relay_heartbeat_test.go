package service

import (
	"testing"
	"time"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleetstats"
	sc "github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestManagedInventoryScopeAndHistory(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sql, _ := db.DB()
	defer sql.Close()
	if err := fleet.Migrate(db); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	n := fleet.Node{ID: "a", CenterID: "one", State: "active", Online: true, LastSeen: &now, Generation: 1, Version: "worker-a",
		Spec: fleet.Spec{Address: "x.test:21117", Settings: fleet.Settings{Name: "X"}}, Limits: fleet.Limits{MaxSessions: 9},
		Sample: fleetstats.Sample{Sessions: 2, Online: true, ProcessID: "p1", BandwidthBPS: 4096}}
	if e := db.Create(&n).Error; e != nil {
		t.Fatal(e)
	}
	other := n
	other.ID = "b"
	other.CenterID = "two"
	other.Version = "worker-b"
	if e := db.Create(&other).Error; e != nil {
		t.Fatal(e)
	}
	other.ID = "gone"
	other.CenterID = "one"
	other.State = "deleted"
	if e := db.Create(&other).Error; e != nil {
		t.Fatal(e)
	}
	open := true
	relay := sc.Relay{ID: "X.test:21117", Native: sc.NativeRelayStatus{State: "online"}, WebSocket: sc.WebSocketRelayStatus{Configured: true, State: "healthy", AdmissionOpen: &open}}
	inv := sc.RelayInventory{Relays: []sc.Relay{relay, {ID: "x.test:21118"}}}
	h, e := attachHeartbeats(t.Context(), db, "one", &inv, now.Add(time.Second))
	x := inv.Relays[0]
	if e != nil || len(h) != 1 || x.Version != "worker-a" || inv.Relays[1].Version != "" || h[x.ID].NodeID != "a" || x.WebSocket.TelemetrySchema != nil || relayState(x, h[x.ID]) != "healthy" || *x.WebSocket.ActiveSessions != 2 || *x.WebSocket.CapacitySessions != 9 || *x.WebSocket.BandwidthBPS != 4096 {
		t.Fatal(e, x, h)
	}
	m := relayMonitor{current: h}
	m.record(inv, now)
	m.last.Managed = h
	if len(m.series[x.ID].points) != 1 {
		t.Fatal("missing chart data")
	}
	// A second observation need not change the centre snapshot ID.
	later := now.Add(14 * time.Second)
	n.LastSeen = &later
	n.Sample.ProcessID = "p2"
	m.current = mergeHeartbeats(&inv, []fleet.Node{n}, later)
	m.record(inv, later)
	if points := m.series[x.ID].points; len(points) != 2 || !points[1].Restart {
		t.Fatal(points)
	}
	n.Generation++
	m.current = mergeHeartbeats(&inv, []fleet.Node{n}, later)
	m.record(inv, later)
	if len(m.series[x.ID].points) != 1 {
		t.Fatal("re-pair retained old history")
	}
}
func TestManagedInventoryRejectsFalseReadiness(t *testing.T) {
	at := time.Now()
	n := fleet.Node{ID: "m", Online: true, LastSeen: &at, Version: "live", Spec: fleet.Spec{Address: "n:21117"}, Sample: fleetstats.Sample{Online: true}}
	closed := false
	set := func(w sc.WebSocketRelayStatus, when time.Time, nodes ...fleet.Node) (sc.Relay, RelayHeartbeat) {
		inv := sc.RelayInventory{Relays: []sc.Relay{{ID: n.Address, WebSocket: w, EligibleFor: []sc.Transport{sc.TransportNative}, Native: sc.NativeRelayStatus{State: "online"}}}}
		h := mergeHeartbeats(&inv, nodes, when)
		return inv.Relays[0], h[n.Address]
	}
	w := sc.WebSocketRelayStatus{Configured: true, State: "healthy", AdmissionOpen: &closed}
	if relayState(set(w, at, n)) != "closed" {
		t.Fatal("ignored centre denial")
	}
	if r, h := set(w, at.Add(fleetstats.HeartbeatTTL), n); relayState(r, h) != "stale" || r.WebSocket.ActiveSessions != nil {
		t.Fatal("stale readings exposed as live")
	}
	if r, h := set(w, at, n, n); r.Version != "" || h.NodeID != "" {
		t.Fatal("ambiguous join")
	}
	schema := 1
	w.TelemetrySchema = &schema
	if r, h := set(w, at, n); r.Version != "" || h.NodeID != "" {
		t.Fatal("overrode static telemetry")
	}
	native := sc.WebSocketRelayStatus{State: "disabled"}
	if relayState(set(native, at, n)) != "nativeOnly" {
		t.Fatal("native node is not a WSS error")
	}
	n.Online = false
	if relayState(set(native, at, n)) != "offline" {
		t.Fatal("ignored offline worker")
	}
}
