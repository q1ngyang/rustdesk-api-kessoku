package service

import (
	"context"
	"errors"
	"fmt"
	sc "github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRelayMonitor(t *testing.T) {
	var m relayMonitor
	var calls atomic.Int32
	fetch := func(context.Context) (sc.RelayInventory, error) {
		calls.Add(1)
		return sc.RelayInventory{HealthSnapshotID: "a", Relays: []sc.Relay{{ID: "a"}}}, nil
	}
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			r, e := m.read(t.Context(), "a", time.Second, fetch)
			if e != nil || len(r.History) != 1 {
				t.Error(r, e)
			}
		})
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
	m.last.Next = time.Time{}
	_, err := m.read(t.Context(), "a", time.Second, func(context.Context) (sc.RelayInventory, error) { return sc.RelayInventory{}, errors.New("offline") })
	if err == nil || m.delay != 2*relayInterval {
		t.Fatal(err, m.delay)
	}
	if _, err = m.read(t.Context(), "a", time.Second, fetch); err == nil || calls.Load() != 1 {
		t.Fatal("cached failure appeared healthy")
	}
}
func TestRelaySeries(t *testing.T) {
	var m relayMonitor
	start := time.Now()
	for i := range maxSamples + 44 {
		proc := "a"
		if i >= maxSamples+41 {
			proc = "b"
		}
		count := uint64(i)
		if i >= maxSamples+41 {
			count -= maxSamples + 41
		}
		inv := sc.RelayInventory{HealthSnapshotID: fmt.Sprint(i), Relays: []sc.Relay{{ID: "x", WebSocket: sc.WebSocketRelayStatus{ProcessInstanceID: &proc, AdmissionRejections: &count}}}}
		for range 2 {
			m.record(inv, start.Add(time.Duration(i)*relayInterval))
			m.last.RelayInventory = inv
		}
	}
	p := m.series["x"].points
	if len(p) != maxSamples || !p[maxSamples-3].Restart || p[maxSamples-3].Rejected != nil || *p[maxSamples-2].Rejected != 1 {
		t.Fatal(len(p))
	}
}

func TestRelayAgesWithinSnapshot(t *testing.T) {
	var m relayMonitor
	schema := 1
	stale := false
	inv := sc.RelayInventory{HealthSnapshotID: "health-1", Relays: []sc.Relay{{ID: "a", Native: sc.NativeRelayStatus{State: "online"}, WebSocket: sc.WebSocketRelayStatus{Configured: true, State: "healthy", TelemetrySchema: &schema, Stale: &stale}}}}
	now := time.Now()
	m.record(inv, now)
	m.last.RelayInventory = inv
	stale = true
	m.record(inv, now.Add(6*time.Second))
	m.record(inv, now.Add(7*time.Second))
	if points := m.series["a"].points; len(points) != 2 || points[1].State != "stale" {
		t.Fatal(points)
	}
}
