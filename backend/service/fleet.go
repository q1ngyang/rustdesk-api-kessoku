package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"gorm.io/gorm"
)

// StartFleet belongs to the public API lifetime, never to a dashboard tab.
// A slow centre must not prevent lease refreshes for other centres.
func (s *StarryControlService) StartFleet(db *gorm.DB) func() {
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	every := func(period time.Duration, f func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.NewTicker(period)
			defer t.Stop()
			for {
				f()
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		}()
	}
	var enabled []string
	for _, i := range s.config.Instances {
		if !i.Enabled || !i.FleetEnabled {
			continue
		}
		enabled = append(enabled, i.ExpectedInstanceID)
		p, _ := s.providers[i.ID].(fleet.Syncer)
		h := fleet.Hub{DB: db.WithContext(ctx), CenterID: i.ExpectedInstanceID}
		var lastQuota, nextDefault time.Time
		every(15*time.Second, func() {
			var count int64
			if err := h.DB.Model(&fleet.Center{}).Where("id = ?", h.CenterID).Count(&count).Error; err != nil || count == 0 {
				return
			}
			now := time.Now().UTC()
			quota := now.Sub(lastQuota) >= 5*time.Minute
			if err := h.Sweep(now, quota); err != nil {
				s.logger.Warn("fleet maintenance failed")
				return
			}
			if quota {
				lastQuota = now
			}
			if p == nil {
				s.logger.Warn("fleet provider unavailable")
				return
			}
			if agent, ok := p.(fleet.GeoAgent); ok && !now.Before(nextDefault) {
				nextDefault = now.Add(time.Minute)
				// Never sacrifice the current v1 lease when an older center does not yet support v2.
				probe, stop := context.WithTimeout(ctx, 6*time.Second)
				err := h.EnsureDefaultRoute(probe, agent)
				stop()
				var geo *fleet.GeoError
				if err != nil && !errors.Is(err, fleet.ErrConflict) && (!errors.As(err, &geo) || geo.Code != "FLEET_V2_DISABLED") {
					s.logger.Warn("default routing not yet confirmed")
				}
			}
			if err := h.Sync(ctx, time.Now().UTC(), p); err != nil && !errors.Is(err, fleet.ErrConflict) {
				s.logger.Warn("fleet sync failed")
			}
		})
	}
	if len(enabled) > 0 {
		every(6*time.Hour, func() {
			if fleet.Prune(db.WithContext(ctx), time.Now().UTC()) != nil {
				s.logger.Warn("fleet retention failed")
			}
		})
		if endpoint := s.config.FleetWebhook; endpoint != "" {
			every(time.Minute, func() {
				if sendFleetAlerts(ctx, db, endpoint, enabled, http.DefaultTransport) != nil {
					s.logger.Warn("fleet webhook failed, will retry")
				}
			})
		}
	}
	return func() { cancel(); wg.Wait() }
}
func sendFleetAlerts(ctx context.Context, db *gorm.DB, endpoint string, enabled []string, transport http.RoundTripper) error {
	var rows []fleet.Event
	if e := db.Where("alert = ? AND center_id IN ?", true, enabled).Order("id").Limit(50).Find(&rows).Error; e != nil || len(rows) == 0 {
		return e
	}
	type alert struct {
		Center string `json:"center_id"`
		fleet.Event
	}
	payload := make([]alert, 0, len(rows))
	ids := []uint64{}
	for _, r := range rows {
		payload = append(payload, alert{r.CenterID, r})
		ids = append(ids, r.ID)
	}
	data, e := json.Marshal(payload)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return errors.New("webhook did not accept events")
	}
	return db.Model(&fleet.Event{}).Where("id IN ?", ids).Update("alert", false).Error
}

func (s *StarryControlService) FleetAgent(id string) (fleet.GeoAgent, error) {
	p, e := s.provider(id, false)
	if e != nil {
		return nil, e
	}
	a, ok := p.(fleet.GeoAgent)
	if !ok {
		return nil, &fleet.GeoError{Status: 404, Code: "FLEET_V2_DISABLED"}
	}
	return a, nil
}
