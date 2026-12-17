// Package fleetstats records cumulative counters from authenticated heartbeats.
// The stable node ID survives re-pairing. It is independent of the address.
package fleetstats

import (
	"errors"
	"math"
	"math/bits"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	// Quarter-hour UTC buckets align with local billing midnights, including
	// e.g. Kathmandu. They bound storage even for rapid heartbeats.
	step      = 15 * time.Minute
	retention = 93 * 24 * time.Hour
	// HeartbeatTTL matches the hub’s admission freshness window.
	HeartbeatTTL = 75 * time.Second
)

// Software is a projection of the authenticated operations report. It is
// stored with its sample so that version changes cannot outlive that sample.
// The meter uses only the process and cumulative counters below.
type Software struct {
	Backend           string `json:"upgrade_backend"`
	SupervisorVersion string `json:"supervisor_version"`
	WorkerVersion     string `json:"worker_version,omitempty"`
	ProcessID         string `json:"process_id,omitempty"`
	Selected          string `json:"selected_release"`
	Recovery          string `json:"recovery"`
	ImageDigest       string `json:"image_digest,omitempty"`
}

type Sample struct {
	Software      *Software `json:"software,omitempty"`
	ProcessID     string    `json:"process_id"`
	Sequence      uint64    `json:"sequence"`
	RXBytes       uint64    `json:"rx_bytes"`
	TXBytes       uint64    `json:"tx_bytes"`
	Sessions      int       `json:"sessions"`
	BandwidthBPS  uint64    `json:"bandwidth_bps"`
	CPUPercent    *float64  `json:"cpu_percent,omitempty"`
	MemoryPercent *float64  `json:"memory_percent,omitempty"`
	DiskPercent   *float64  `json:"disk_percent,omitempty"`
	Online        bool      `json:"online"`
}

func (s Sample) validate() error {
	if !s.Online {
		return nil
	}
	if strings.TrimSpace(s.ProcessID) == "" || len(s.ProcessID) > 128 || s.Sequence > math.MaxInt64 ||
		s.RXBytes > math.MaxInt64 || s.TXBytes > math.MaxInt64 || s.BandwidthBPS > math.MaxInt64 ||
		s.Sessions < 0 || s.Sessions > math.MaxInt32 {
		return errors.New("invalid fleet counter")
	}
	for _, p := range []*float64{s.CPUPercent, s.MemoryPercent, s.DiskPercent} {
		if p != nil && (math.IsNaN(*p) || *p < 0 || *p > 100) {
			return errors.New("invalid fleet utilization")
		}
	}
	return nil
}

type fleetMeter struct {
	NodeID                   string `gorm:"primaryKey;size:128"`
	StartMS, SeenMS, MeterMS int64
	Online                   bool
	ProcessID                string `gorm:"size:128"`
	Seq, RX, TX              uint64
	TotalRX, TotalTX         uint64
	Samples, Gaps            int64
}

// Keep a replay fence across restarts. The enclosing node protocol checks
// freshness independently and revokes previous enrollment keys.
type fleetRetired struct {
	NodeID    string `gorm:"primaryKey;size:128"`
	ProcessID string `gorm:"primaryKey;size:128"`
	RetiredMS int64  `gorm:"index"`
}

type fleetBucket struct {
	NodeID                                 string `gorm:"primaryKey;size:128"`
	BucketMS                               int64  `gorm:"primaryKey;autoIncrement:false;index"`
	RX, TX                                 uint64
	KnownMS, UpMS                          int64
	Samples, Gaps, Restarts                int64
	Sessions                               *int
	BandwidthBPS                           *uint64
	CPUPercent, MemoryPercent, DiskPercent *float64
}

// A counter can span a collection outage. Preserve the interval rather
// than charging it all to the recovery month or writing months of rows.
type fleetInterval struct {
	NodeID  string `gorm:"primaryKey;size:128"`
	UntilMS int64  `gorm:"primaryKey;autoIncrement:false;index"`
	FromMS  int64
	RX, TX  uint64
}

func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(&fleetMeter{}, &fleetRetired{}, &fleetBucket{}, &fleetInterval{})
}

// ResetBaseline runs alongside key revocation. The next report establishes
// a fresh baseline without charging counters from outside the enrollment.
func ResetBaseline(db *gorm.DB, nodeID string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&fleetMeter{}).Where("node_id = ?", nodeID).
			Select("SeenMS", "MeterMS", "Online", "ProcessID", "Seq", "RX", "TX").Updates(fleetMeter{}).Error; err != nil {
			return err
		}
		return tx.Where("node_id = ?", nodeID).Delete(&fleetRetired{}).Error
	})
}

// Prune leaves lifetime totals and the current meter intact.
func Prune(db *gorm.DB, now time.Time) error {
	cut := now.Add(-retention).Truncate(step).UnixMilli()
	if err := db.Where("bucket_ms < ?", cut).Delete(&fleetBucket{}).Error; err != nil {
		return err
	}
	if err := db.Where("until_ms < ?", cut).Delete(&fleetInterval{}).Error; err != nil {
		return err
	}
	return db.Where("retired_ms < ?", cut).Delete(&fleetRetired{}).Error
}

// Record uses reception time from the center, never a node clock. Online=false
// denotes a confirmed failed probe. Missing telemetry alone is unknown.
// Within each process, sequence and counters are monotone; first contact
// establishes a baseline so pre-enrollment traffic is not billed.
func Record(db *gorm.DB, nodeID string, at time.Time, s Sample) error {
	_, err := RecordAccepted(db, nodeID, at, s)
	return err
}

// RecordAccepted reports whether the sample advanced the meter. Late,
// duplicate or retired-process samples must not refresh online state.
func RecordAccepted(db *gorm.DB, nodeID string, at time.Time, s Sample) (bool, error) {
	if strings.TrimSpace(nodeID) == "" || len(nodeID) > 128 || at.UnixMilli() <= 0 {
		return false, errors.New("invalid fleet sample identity or time")
	}
	if err := s.validate(); err != nil {
		return false, err
	}
	ms := at.UnixMilli()
	accepted := false
	err := db.Transaction(func(tx *gorm.DB) error {
		// Serialize concurrent reports on this key, including first contact.
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&fleetMeter{NodeID: nodeID}).Error; err != nil {
			return err
		}
		var m fleetMeter
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("node_id = ?", nodeID).Take(&m).Error; err != nil {
			return err
		}
		if ms < m.SeenMS || (ms == m.SeenMS && !s.Online) {
			return nil
		}
		restart := s.Online && m.ProcessID != "" && m.ProcessID != s.ProcessID
		if restart {
			var count int64
			if err := tx.Model(&fleetRetired{}).Where("node_id = ? AND process_id = ?", nodeID, s.ProcessID).Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				return nil
			}
			if err := tx.Create(&fleetRetired{NodeID: nodeID, ProcessID: m.ProcessID, RetiredMS: ms}).Error; err != nil {
				return err
			}
		}
		var rx, txBytes uint64
		if s.Online && m.ProcessID != "" {
			if restart {
				rx, txBytes = s.RXBytes, s.TXBytes
			} else {
				if s.Sequence <= m.Seq {
					return nil
				}
				if s.RXBytes < m.RX || s.TXBytes < m.TX {
					return errors.New("fleet counter decreased without a new process ID")
				}
				rx, txBytes = s.RXBytes-m.RX, s.TXBytes-m.TX
			}
			if m.TotalRX > math.MaxInt64-rx || m.TotalTX > math.MaxInt64-txBytes {
				return errors.New("fleet totals out of range")
			}
		}

		buckets := make(map[int64]*fleetBucket)
		load := func(t int64) (*fleetBucket, error) {
			key := floor(t)
			if b := buckets[key]; b != nil {
				return b, nil
			}
			b := &fleetBucket{NodeID: nodeID, BucketMS: key}
			if err := tx.Where("node_id = ? AND bucket_ms = ?", nodeID, key).Limit(1).Find(b).Error; err != nil {
				return nil, err
			}
			buckets[key] = b
			return b, nil
		}
		b, err := load(ms)
		if err != nil {
			return err
		}
		repaired := m.StartMS != 0 && m.SeenMS == 0
		if m.StartMS == 0 {
			m.StartMS = ms
		}
		gap := m.SeenMS != 0 && ms-m.SeenMS >= HeartbeatTTL.Milliseconds()
		if m.SeenMS != 0 && !gap && !restart {
			prev, err := load(m.SeenMS)
			if err != nil {
				return err
			}
			addObservation(prev, b, m.SeenMS, ms, m.Online)
		}
		if gap || restart || repaired {
			b.Gaps++
			m.Gaps++
		}
		if restart {
			b.Restarts++
		}
		if s.Online {
			switch {
			case restart || m.MeterMS == 0 || ms == m.MeterMS:
				b.RX += rx
				b.TX += txBytes
			case ms-m.MeterMS >= HeartbeatTTL.Milliseconds():
				if rx+txBytes > 0 {
					if err := tx.Create(&fleetInterval{NodeID: nodeID, FromMS: m.MeterMS, UntilMS: ms, RX: rx, TX: txBytes}).Error; err != nil {
						return err
					}
				}
			case m.MeterMS < b.BucketMS:
				prev, err := load(m.MeterMS)
				if err != nil {
					return err
				}
				leftRX := share(rx, b.BucketMS-m.MeterMS, ms-m.MeterMS)
				leftTX := share(txBytes, b.BucketMS-m.MeterMS, ms-m.MeterMS)
				prev.RX += leftRX
				prev.TX += leftTX
				b.RX += rx - leftRX
				b.TX += txBytes - leftTX
			default:
				b.RX += rx
				b.TX += txBytes
			}
			b.Sessions = peak(b.Sessions, &s.Sessions)
			b.BandwidthBPS = peak(b.BandwidthBPS, &s.BandwidthBPS)
			b.CPUPercent = peak(b.CPUPercent, s.CPUPercent)
			b.MemoryPercent = peak(b.MemoryPercent, s.MemoryPercent)
			b.DiskPercent = peak(b.DiskPercent, s.DiskPercent)
			b.Samples++
			m.Samples++
			m.MeterMS, m.ProcessID, m.Seq, m.RX, m.TX = ms, s.ProcessID, s.Sequence, s.RXBytes, s.TXBytes
			m.TotalRX += rx
			m.TotalTX += txBytes
		}
		m.SeenMS, m.Online = ms, s.Online
		for _, row := range buckets {
			if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(row).Error; err != nil {
				return err
			}
		}
		accepted = true
		return tx.Save(&m).Error
	})
	return accepted && err == nil, err
}

func floor(ms int64) int64 { return ms - ms%step.Milliseconds() }

// addObservation is used only for adjacent buckets separated by < HeartbeatTTL.
func addObservation(prev, b *fleetBucket, from, to int64, online bool) {
	before := max(0, b.BucketMS-from)
	after := to - from - before
	prev.KnownMS += before
	b.KnownMS += after
	if online {
		prev.UpMS += before
		b.UpMS += after
	}
}

func peak[T int | uint64 | float64](a, b *T) *T {
	if a == nil || (b != nil && *b > *a) {
		return b
	}
	return a
}

// Avoid loss of precision and overflow on large byte deltas.
func share(bytes uint64, elapsed, length int64) uint64 {
	hi, lo := bits.Mul64(bytes, uint64(elapsed))
	n, _ := bits.Div64(hi, lo, uint64(length))
	return n
}
