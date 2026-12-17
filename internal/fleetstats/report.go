package fleetstats

import (
	"errors"
	"time"
	_ "time/tzdata" // standalone binaries and slim images may omit zoneinfo

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Traffic struct {
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	RXBytes   uint64    `json:"rx_bytes"`
	TXBytes   uint64    `json:"tx_bytes"`
	Samples   int64     `json:"samples"`
	Gaps      int64     `json:"gaps"`
	Estimated bool      `json:"estimated"`
}

type Health struct {
	AvailabilityPercent *float64 `json:"availability_percent"`
	CoveragePercent     float64  `json:"coverage_percent"`
	Gaps                int64    `json:"gaps"`
	Restarts            int64    `json:"restarts"`
	known, up           int64
}

type Point struct {
	Samples       int64     `json:"samples"`
	At            time.Time `json:"at"`
	RXBytes       uint64    `json:"rx_bytes"`
	TXBytes       uint64    `json:"tx_bytes"`
	Sessions      *int      `json:"sessions"`
	BandwidthBPS  *uint64   `json:"bandwidth_bps"`
	CPUPercent    *float64  `json:"cpu_percent"`
	MemoryPercent *float64  `json:"memory_percent"`
	DiskPercent   *float64  `json:"disk_percent"`
	Health
}

type Summary struct {
	Span          string  `json:"span"`
	ResetDay      int     `json:"reset_day"`
	Timezone      string  `json:"timezone"`
	Today         Traffic `json:"today"`
	CalendarMonth Traffic `json:"calendar_month"`
	Current       Traffic `json:"current"`
	Previous      Traffic `json:"previous"`
	Lifetime      Traffic `json:"lifetime"`
	Health
	Points []Point `json:"points"`
}

func location(day int, zone string) (*time.Location, error) {
	if day < 1 || day > 31 {
		return nil, errors.New("traffic reset day must be between 1 and 31")
	}
	if zone == "" {
		return time.UTC, nil
	}
	if zone == "Local" || len(zone) > 128 {
		return nil, errors.New("expected an IANA time zone")
	}
	return time.LoadLocation(zone)
}

func Validate(resetDay int, timezone string) error {
	_, err := location(resetDay, timezone)
	return err
}

// Some time zones move their clocks at midnight. Go may resolve a
// nonexistent 00:00 to the previous calendar day. In that case take
// the transition instant (the first available time on the new day).
func civilStart(y int, m time.Month, d int, loc *time.Location) time.Time {
	y, m, d = time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Date()
	t := time.Date(y, m, d, 0, 0, 0, 0, loc)
	if t.Day() != d {
		if _, next := t.ZoneBounds(); !next.IsZero() {
			return next
		}
	}
	return t
}

// Anchor each month independently. Adding a month to Feb 28 loses a day-31
// billing anchor, and adding one to Jan 31 skips February altogether.
func monthly(now time.Time, day int) (Traffic, Traffic) {
	boundary := func(offset int) time.Time {
		y, m, _ := now.Date()
		m += time.Month(offset)
		last := time.Date(y, m+1, 0, 12, 0, 0, 0, now.Location()).Day()
		return civilStart(y, m, min(day, last), now.Location())
	}
	i := 0
	if now.Before(boundary(0)) {
		i--
	}
	start := boundary(i)
	return Traffic{Start: start, End: boundary(i + 1)}, Traffic{Start: boundary(i - 1), End: start}
}

func (h *Health) add(b *fleetBucket) {
	h.known += b.KnownMS
	h.up += b.UpMS
	h.Gaps += b.Gaps
	h.Restarts += b.Restarts
}

func (h *Health) finish(duration int64) {
	if h.known > 0 {
		available := 100 * float64(h.up) / float64(h.known)
		h.AvailabilityPercent = &available
	}
	if duration > 0 {
		h.CoveragePercent = min(100, 100*float64(h.known)/float64(duration))
	}
}

func (p *Point) add(b *fleetBucket) {
	p.Health.add(b)
	p.Samples += b.Samples
	p.RXBytes += b.RX
	p.TXBytes += b.TX
	p.Sessions = peak(p.Sessions, b.Sessions)
	p.BandwidthBPS = peak(p.BandwidthBPS, b.BandwidthBPS)
	p.CPUPercent = peak(p.CPUPercent, b.CPUPercent)
	p.MemoryPercent = peak(p.MemoryPercent, b.MemoryPercent)
	p.DiskPercent = peak(p.DiskPercent, b.DiskPercent)
}

// Report aggregates peak gauges and counter deltas over a current trailing
// window. Missing time remains unknown, separate from confirmed downtime.
// Use UTC boundaries for chart buckets and local civil days for billing.
func Report(db *gorm.DB, nodeID string, now time.Time, resetDay int, timezone, span string) (Summary, error) {
	loc, err := location(resetDay, timezone)
	if err != nil {
		return Summary{}, err
	}
	window, width := time.Duration(0), time.Duration(0)
	switch span {
	case "24h":
		window, width = 24*time.Hour, step
	case "7d":
		window, width = 7*24*time.Hour, time.Hour
	case "30d":
		window, width = 30*24*time.Hour, 6*time.Hour
	case "90d":
		window, width = 90*24*time.Hour, 12*time.Hour
	default:
		return Summary{}, errors.New("invalid fleet history span")
	}

	var m fleetMeter
	var rows []fleetBucket
	var intervals []fleetInterval
	result := Summary{Span: span, ResetDay: resetDay, Timezone: loc.String()}
	var start int64
	err = db.Transaction(func(tx *gorm.DB) error {
		// Snapshot the lifetime meter and buckets from one committed report.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("node_id = ?", nodeID).Limit(1).Find(&m).Error; err != nil {
			return err
		}
		if m.SeenMS > now.UnixMilli() {
			now = time.UnixMilli(m.SeenMS)
		}
		now = now.In(loc)
		today := civilStart(now.Year(), now.Month(), now.Day(), loc)
		result.Today = Traffic{Start: today, End: civilStart(now.Year(), now.Month(), now.Day()+1, loc)}
		result.CalendarMonth, _ = monthly(now, 1)
		result.Current, result.Previous = monthly(now, resetDay)
		start = now.Add(-window).Truncate(step).UnixMilli()
		from := min(start, result.Previous.Start.UnixMilli(), result.CalendarMonth.Start.UnixMilli())
		if err := tx.Where("node_id = ? AND bucket_ms >= ?", nodeID, from).Find(&rows).Error; err != nil {
			return err
		}
		return tx.Where("node_id = ? AND until_ms >= ?", nodeID, from).Find(&intervals).Error
	})
	if err != nil {
		return Summary{}, err
	}

	end := now.UnixMilli()
	result.Lifetime = Traffic{End: now, RXBytes: m.TotalRX, TXBytes: m.TotalTX, Samples: m.Samples, Gaps: m.Gaps}
	if m.StartMS != 0 {
		result.Lifetime.Start = time.UnixMilli(m.StartMS).In(loc)
	}
	w := width.Milliseconds()
	result.Points = make([]Point, (end-start)/w+1)
	for i := range result.Points {
		result.Points[i].At = time.UnixMilli(start + int64(i)*w).UTC()
	}
	periods := []*Traffic{&result.Today, &result.CalendarMonth, &result.Current, &result.Previous}
	add := func(b *fleetBucket) {
		for _, p := range periods {
			if b.BucketMS >= p.Start.UnixMilli() && b.BucketMS < p.End.UnixMilli() {
				p.RXBytes += b.RX
				p.TXBytes += b.TX
				p.Samples += b.Samples
				p.Gaps += b.Gaps
			}
		}
		if b.BucketMS >= start && b.BucketMS <= end {
			result.Health.add(b)
			result.Points[(b.BucketMS-start)/w].add(b)
		}
	}
	for i := range rows {
		add(&rows[i])
	}
	// Preview time since the latest heartbeat only while fresh. This is
	// never persisted, so repeated reads cannot inflate totals.
	if m.SeenMS != 0 && end-m.SeenMS < HeartbeatTTL.Milliseconds() {
		prev, b := fleetBucket{BucketMS: floor(m.SeenMS)}, fleetBucket{BucketMS: floor(end)}
		addObservation(&prev, &b, m.SeenMS, end, m.Online)
		add(&prev)
		add(&b)
	}
	for _, v := range intervals {
		for _, p := range periods {
			p.include(v)
		}
		for i := max(0, (v.FromMS-start)/w); i < int64(len(result.Points)) && start+i*w < v.UntilMS; i++ {
			rx, tx := v.between(start+i*w, start+(i+1)*w)
			result.Points[i].RXBytes += rx
			result.Points[i].TXBytes += tx
		}
	}
	result.Health.finish(end - max(m.StartMS, start))
	for i := range result.Points {
		at := result.Points[i].At.UnixMilli()
		result.Points[i].Health.finish(min(end, at+w) - max(m.StartMS, at))
	}
	return result, nil
}

// Linear interpolation is only an estimate across an outage. Differences
// of cumulative shares conserve every byte, even across many reset dates.
func (v fleetInterval) between(start, end int64) (uint64, uint64) {
	lo, hi := max(v.FromMS, start), min(v.UntilMS, end)
	if hi <= lo {
		return 0, 0
	}
	delta := func(b uint64) uint64 {
		return share(b, hi-v.FromMS, v.UntilMS-v.FromMS) - share(b, lo-v.FromMS, v.UntilMS-v.FromMS)
	}
	return delta(v.RX), delta(v.TX)
}

// Current is the compact path for quota monitoring. It loads no historical
// gauge rows and can reuse a transaction that just accepted a sample.
func Current(db *gorm.DB, nodeID string, now time.Time, resetDay int, timezone string) (Traffic, error) {
	rows, err := CurrentBatch(db, []string{nodeID}, now, resetDay, timezone)
	return rows[nodeID], err
}

// CurrentBatch reads only the monthly sums and the intervals spanning gaps.
// The caller groups authorized nodes by reset day and time zone.
func CurrentBatch(db *gorm.DB, ids []string, now time.Time, resetDay int, timezone string) (map[string]Traffic, error) {
	loc, err := location(resetDay, timezone)
	if err != nil {
		return nil, err
	}
	current, _ := monthly(now.In(loc), resetDay)
	return trafficBatch(db, ids, current, now)
}

// Last30DaysBatch uses one rolling UTC interval regardless of billing date.
// Only the oldest partial bucket requires prorating. The current bucket
// contains observed deltas only. Preserve the exact interval for gap data.
func Last30DaysBatch(db *gorm.DB, ids []string, now time.Time) (map[string]Traffic, error) {
	end := now.UTC()
	return trafficBatch(db, ids, Traffic{Start: end.Add(-30 * 24 * time.Hour), End: end}, end)
}

func trafficBatch(db *gorm.DB, ids []string, current Traffic, asOf time.Time) (map[string]Traffic, error) {
	start, end := current.Start.UnixMilli(), asOf.UnixMilli()+1
	edge := floor(start)
	out := make(map[string]Traffic, len(ids))
	for _, id := range ids {
		out[id] = current
	}
	for len(ids) > 0 {
		size := min(len(ids), 256)
		group := ids[:size]
		ids = ids[size:]
		var totals []struct {
			NodeID        string
			RX, TX        uint64
			Samples, Gaps int64
		}
		if err := db.Model(&fleetBucket{}).Where("node_id IN ? AND bucket_ms >= ? AND bucket_ms < ?", group, start, end).
			Select("node_id, SUM(rx) AS rx, SUM(tx) AS tx, SUM(samples) AS samples, SUM(gaps) AS gaps").
			Group("node_id").Scan(&totals).Error; err != nil {
			return nil, err
		}
		for _, row := range totals {
			t := current
			t.RXBytes, t.TXBytes, t.Samples, t.Gaps = row.RX, row.TX, row.Samples, row.Gaps
			out[row.NodeID] = t
		}
		if edge != start {
			var partial []fleetBucket
			if err := db.Where("node_id IN ? AND bucket_ms = ?", group, edge).Find(&partial).Error; err != nil {
				return nil, err
			}
			for _, b := range partial {
				t := out[b.NodeID]
				t.include(fleetInterval{FromMS: edge, UntilMS: edge + step.Milliseconds(), RX: b.RX, TX: b.TX})
				if b.Samples > 0 || b.Gaps > 0 {
					t.Estimated = true
				}
				t.Gaps += b.Gaps
				out[b.NodeID] = t
			}
		}
		var intervals []fleetInterval
		if err := db.Where("node_id IN ? AND until_ms > ? AND from_ms < ?", group, start, end).Find(&intervals).Error; err != nil {
			return nil, err
		}
		for _, v := range intervals {
			t := out[v.NodeID]
			t.include(v)
			out[v.NodeID] = t
		}
	}
	return out, nil
}

func (p *Traffic) include(v fleetInterval) {
	rx, tx := v.between(p.Start.UnixMilli(), p.End.UnixMilli())
	if rx+tx > 0 {
		p.RXBytes += rx
		p.TXBytes += tx
		p.Estimated = true
	}
}
