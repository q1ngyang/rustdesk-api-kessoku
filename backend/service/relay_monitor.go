package service

import (
	"context"
	"sync"
	"time"

	sc "github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
)

// Sampling is demand-driven. Each managed center has at most one read in
// flight. Leaving the page stops requests and no administrator identity is
// kept by a background task.
const relayInterval = 10 * time.Second
const maxSamples = 361

type RelaySample struct {
	At       time.Time `json:"at"`
	Sessions *int      `json:"sessions"`
	State    string    `json:"state"`
	Restart  bool      `json:"restart,omitempty"`
	Rejected *uint64   `json:"rejected,omitempty"`
	Gap      bool      `json:"gap,omitempty"`
}
type RelayReport struct {
	sc.RelayInventory
	Sampled    time.Time                 `json:"sampled_at"`
	Next       time.Time                 `json:"next_read_at"`
	Managed    map[string]RelayHeartbeat `json:"managed,omitempty"`
	HistoryFor string                    `json:"history_for,omitempty"`
	History    []RelaySample             `json:"history,omitempty"`
}
type relaySeries struct {
	points     []RelaySample
	nodeID     string
	generation uint64
	process    string
	rejected   *uint64
}
type relayMonitor struct {
	center  string
	current map[string]RelayHeartbeat
	mu      sync.Mutex
	pending chan struct{}
	last    RelayReport
	failure error
	delay   time.Duration
	series  map[string]*relaySeries
}

func relayState(r sc.Relay, managed RelayHeartbeat) string {
	w := r.WebSocket
	switch {
	case managed.NodeID != "" && !managed.Fresh:
		return "stale"
	case r.Native.State == "offline" || (managed.NodeID != "" && !managed.Online):
		return "offline"
	case !w.Configured && w.State == "disabled" && r.Native.State == "online" && len(r.EligibleFor) == 1 && r.EligibleFor[0] == sc.TransportNative:
		if w.Stale != nil && *w.Stale {
			return "stale"
		}
		return admissionState(w, "nativeOnly")
	case !w.Configured:
		return "unconfigured"
	case w.State == "unknown" || w.State == "pending":
		return "waiting"
	case w.State != "healthy" || r.Native.State != "online":
		return "degraded"
	}
	state := "healthy"
	if w.TelemetrySchema == nil && managed.NodeID == "" {
		state = "legacy"
	}
	if w.Stale != nil && *w.Stale {
		if state == "legacy" {
			return state
		}
		return "stale"
	}
	return admissionState(w, state)
}
func admissionState(w sc.WebSocketRelayStatus, state string) string {
	switch {
	case w.Draining != nil && *w.Draining:
		return "draining"
	case w.CapacitySessions != nil && *w.CapacitySessions > 0 && w.ActiveSessions != nil && *w.ActiveSessions >= *w.CapacitySessions:
		return "full"
	case w.AdmissionOpen != nil && !*w.AdmissionOpen:
		return "closed"
	default:
		return state
	}
}
func (m *relayMonitor) record(inv sc.RelayInventory, now time.Time) {
	same := m.last.HealthSnapshotID == inv.HealthSnapshotID && m.last.ConfigGeneration == inv.ConfigGeneration
	next := make(map[string]*relaySeries)
	for i, r := range inv.Relays {
		if i >= 256 {
			break
		}
		s := m.series[r.ID]
		h := m.current[r.ID]
		if s == nil || s.nodeID != h.NodeID || s.generation != h.generation {
			s = &relaySeries{nodeID: h.NodeID, generation: h.generation}
		}
		p := RelaySample{At: now, Sessions: r.WebSocket.ActiveSessions, State: relayState(r, h)}
		if p.State == "stale" || p.State == "offline" {
			p.Sessions = nil
		}
		if n := len(s.points); n > 0 {
			// Starry can age out telemetry without changing the snapshot ID.
			// Keep the transition but do not add repeated observations.
			prev := m.last.Managed[r.ID]
			unchanged := h.NodeID == "" || (h.LastSeen != nil && prev.LastSeen != nil && h.LastSeen.Equal(*prev.LastSeen))
			if same && unchanged && s.points[n-1].State == p.State {
				next[r.ID] = s
				continue
			}
			p.Gap = now.Sub(s.points[n-1].At) > 30*time.Second
		}
		w := r.WebSocket
		if h.process != "" {
			p.Restart = s.process != "" && h.process != s.process
			s.process = h.process
		} else if w.ProcessInstanceID != nil {
			proc := *w.ProcessInstanceID
			p.Restart = s.process != "" && s.process != proc
			if !p.Restart && proc != "" && s.rejected != nil && w.AdmissionRejections != nil && *w.AdmissionRejections >= *s.rejected {
				delta := *w.AdmissionRejections - *s.rejected
				p.Rejected = &delta
			}
			s.process = proc
			s.rejected = w.AdmissionRejections
		}
		s.points = append(s.points, p)
		for len(s.points) > maxSamples || now.Sub(s.points[0].At) > time.Hour {
			s.points = s.points[1:]
		}
		next[r.ID] = s
	}
	m.series = next
}

func (m *relayMonitor) read(ctx context.Context, relay string, timeout time.Duration, fetch func(context.Context) (sc.RelayInventory, error)) (RelayReport, error) {
	for {
		m.mu.Lock()
		if wait := m.pending; wait != nil {
			m.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return RelayReport{}, ctx.Err()
			}
		}
		now := time.Now().UTC()
		if now.Before(m.last.Next) {
			result, err := m.last, m.failure
			if s := m.series[relay]; s != nil {
				result.HistoryFor = relay
				for _, p := range s.points {
					if now.Sub(p.At) <= time.Hour {
						result.History = append(result.History, p)
					}
				}
			}
			m.mu.Unlock()
			if err != nil {
				return RelayReport{}, err
			}
			return result, nil
		}
		m.pending = make(chan struct{})
		m.mu.Unlock()
		bounded, cancel := context.WithTimeout(ctx, timeout)
		inv, err := fetch(bounded)
		var managed map[string]RelayHeartbeat
		if err == nil && m.center != "" {
			managed, err = attachHeartbeats(bounded, DB, m.center, &inv, time.Now().UTC())
		}
		cancel()
		m.mu.Lock()
		now = time.Now().UTC()
		if err == nil {
			m.current = managed
			m.record(inv, now)
			m.delay = relayInterval
			m.last = RelayReport{RelayInventory: inv, Sampled: now, Managed: managed}
		} else if ctx.Err() != nil {
			close(m.pending)
			m.pending = nil
			m.mu.Unlock()
			return RelayReport{}, ctx.Err()
		} else {
			m.delay = min(time.Minute, max(relayInterval, m.delay*2))
		}
		m.failure = err
		m.last.Next = now.Add(m.delay)
		close(m.pending)
		m.pending = nil
		m.mu.Unlock()
	}
}

func (s *StarryControlService) RelayReport(ctx context.Context, id, relay string) (RelayReport, error) {
	s = s.live()
	return auditedControlCall(s, ctx, "server_control.relays.read", id, nil, func() (RelayReport, error) {
		provider, err := s.provider(id, false)
		if err != nil {
			return RelayReport{}, err
		}
		monitor := &relayMonitor{}
		for _, i := range s.effectiveControl().Instances {
			if i.ID == id && i.Enabled && i.FleetEnabled {
				monitor.center = i.ExpectedInstanceID
				break
			}
		}
		value, _ := s.monitors.LoadOrStore(id, monitor)
		return value.(*relayMonitor).read(ctx, relay, s.effectiveControl().Timeout(), provider.Relays)
	})
}
