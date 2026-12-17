package fleetstats

import (
	"math"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")+"?_busy_timeout=5000"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sql, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sql.Close() })
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func at(s string) time.Time {
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return v
}

func put(t *testing.T, db *gorm.DB, stamp time.Time, s Sample) {
	t.Helper()
	if err := Record(db, "node", stamp, s); err != nil {
		t.Fatal(err)
	}
}

func sample(seq, rx, tx uint64) Sample {
	return Sample{ProcessID: "proc0", Online: true, Sequence: seq, RXBytes: rx, TXBytes: tx}
}

func read(t *testing.T, db *gorm.DB, now time.Time) Summary {
	t.Helper()
	r, err := Report(db, "node", now, 31, "Asia/Singapore", "24h")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestBilling(t *testing.T) {
	for _, test := range []struct{ now, begin, end string }{
		{"2024-02-28T23:59:59+08:00", "2024-01-31", "2024-02-29"},
		{"2024-02-29T00:00:00+08:00", "2024-02-29", "2024-03-31"},
		{"2025-03-30T01:00:00+08:00", "2025-02-28", "2025-03-31"},
		{"2025-12-31T00:00:00+08:00", "2025-12-31", "2026-01-31"},
	} {
		current, prev := monthly(at(test.now), 31)
		if current.Start.Format(time.DateOnly) != test.begin || current.End.Format(time.DateOnly) != test.end || prev.End != current.Start {
			t.Errorf("unexpected boundaries at %s: %+v %+v", test.now, current, prev)
		}
	}
	db := testDB(t)
	ts := at("2025-02-28T00:00:00+08:00")
	put(t, db, ts.Add(-30*time.Second), sample(1, 100, 100))
	put(t, db, ts.Add(30*time.Second), sample(2, 201, 120))
	r := read(t, db, ts.Add(time.Minute))
	if r.Current.RXBytes != 51 || r.Previous.RXBytes != 50 || r.Today.TXBytes != 10 || r.CalendarMonth.RXBytes != 101 || r.Lifetime.TXBytes != 20 {
		t.Fatalf("billing split: %+v %+v %+v %+v", r.Current, r.Previous, r.CalendarMonth, r.Lifetime)
	}
	alt, err := Report(db, "node", ts.Add(time.Minute), 1, "", "7d")
	if err != nil || alt.Current != alt.CalendarMonth || alt.Current.RXBytes != 101 || alt.Today.RXBytes != 101 || alt.Timezone != "UTC" {
		t.Fatalf("re-aggregating with UTC: %+v %v", alt.Current, err)
	}
	dst, err := Report(db, "node", at("2025-03-09T13:00:00Z"), 1, "America/New_York", "24h")
	if err != nil || dst.Today.End.Sub(dst.Today.Start) != 23*time.Hour {
		t.Fatalf("DST: %+v %v", dst.Today, err)
	}
}

func TestDeduplication(t *testing.T) {
	db := testDB(t)
	ts := at("2025-03-01T15:00:00Z")
	put(t, db, ts, sample(1, 1000, 400))
	put(t, db, ts, sample(2, 1010, 410))
	put(t, db, ts, sample(2, 1010, 410))
	put(t, db, ts.Add(time.Second), sample(1, 1000, 400))
	put(t, db, ts.Add(-time.Minute), sample(4, 1400, 600))
	if err := Record(db, "node", ts.Add(time.Second), sample(3, 0, 420)); err == nil {
		t.Fatal("counter regression accepted")
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	next := sample(1, 70, 10)
	next.ProcessID = "proc1"
	put(t, db, ts.Add(time.Minute), next)
	put(t, db, ts.Add(time.Minute*2), sample(9, 5000, 5000)) // retired process
	if err := Record(db, "other", ts, next); err != nil {
		t.Fatal(err)
	}
	r := read(t, db, ts.Add(2*time.Minute))
	if r.Lifetime.RXBytes != 80 || r.Lifetime.TXBytes != 20 || r.Lifetime.Samples != 3 || r.Restarts != 1 || r.Gaps != 1 {
		t.Fatalf("incorrect restart handling: %+v %+v", r.Lifetime, r.Health)
	}
}

func TestConcurrentReports(t *testing.T) {
	db := testDB(t)
	ts := at("2025-12-15T00:00:00Z")
	put(t, db, ts, sample(1, 100, 200))
	var wg sync.WaitGroup
	for i := 2; i <= 20; i++ {
		wg.Add(1)
		go func(n uint64) {
			defer wg.Done()
			if err := Record(db, "node", ts.Add(time.Duration(n)*time.Second), sample(n, 100*n, 200*n)); err != nil {
				t.Error(err)
			}
		}(uint64(i))
	}
	wg.Wait()
	r := read(t, db, ts.Add(time.Minute))
	if r.Lifetime.RXBytes != 1900 || r.Lifetime.TXBytes != 3800 || r.Current.RXBytes != 1900 {
		t.Fatalf("concurrent double charge %+v", r.Lifetime)
	}
}

func TestOutageAndRetention(t *testing.T) {
	db := testDB(t)
	ts := at("2025-03-31T00:00:00+08:00")
	put(t, db, ts.Add(-24*time.Hour), sample(1, 0, 0))
	put(t, db, ts.Add(24*time.Hour), sample(2, 101, 200))
	now := ts.Add(24 * time.Hour)
	r := read(t, db, now)
	if !r.Current.Estimated || !r.Previous.Estimated || r.Previous.RXBytes != 50 || r.Current.RXBytes != 51 || r.CoveragePercent != 0 || r.AvailabilityPercent != nil || r.Gaps != 1 {
		t.Fatalf("outage: %+v %+v %+v", r.Previous, r.Current, r.Health)
	}
	if err := Prune(db, now.Add(retention+time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, model := range []any{&fleetBucket{}, &fleetInterval{}} {
		var rows int64
		if err := db.Model(model).Count(&rows).Error; err != nil || rows != 0 {
			t.Fatalf("prune failed: %T %d %v", model, rows, err)
		}
	}
	r = read(t, db, now.Add(retention+time.Hour))
	if r.Lifetime.TXBytes != 200 || r.Current.TXBytes != 0 {
		t.Fatalf("lost totals: %+v", r.Lifetime)
	}
}

func TestAvailability(t *testing.T) {
	db := testDB(t)
	ts := at("2025-02-12T00:14:00Z")
	s := sample(0, 0, 0)
	percent := 89.5
	s.Sessions, s.BandwidthBPS, s.CPUPercent = 25, 5000, &percent
	put(t, db, ts, s)
	put(t, db, ts.Add(time.Minute), sample(1, 50, 100))
	put(t, db, ts.Add(2*time.Minute), Sample{Online: false})
	put(t, db, ts.Add(3*time.Minute), sample(2, 100, 200))
	now := ts.Add(4 * time.Minute)
	for _, span := range []string{"24h", "7d", "30d", "90d"} {
		r, err := Report(db, "node", now, 1, "UTC", span)
		if err != nil {
			t.Fatal(err)
		}
		if r.AvailabilityPercent == nil || *r.AvailabilityPercent != 75 || r.CoveragePercent != 100 || r.Gaps != 0 {
			t.Fatalf("availability %s: %+v", span, r.Health)
		}
		var cpu *float64
		var rx uint64
		for _, p := range r.Points {
			rx += p.RXBytes
			if p.CPUPercent != nil {
				cpu = p.CPUPercent
				if *p.Sessions != 25 || *p.BandwidthBPS != 5000 || p.MemoryPercent != nil {
					t.Fatalf("gauges: %+v", p)
				}
			}
		}
		if cpu == nil || *cpu != percent || rx != 100 {
			t.Fatalf("missing trend %s", span)
		}
	}
}

func TestValidation(t *testing.T) {
	db := testDB(t)
	if Validate(0, "UTC") == nil || Validate(1, "Nonexistent") == nil || Validate(32, "") == nil || Validate(1, "Local") == nil {
		t.Fatal("invalid billing settings accepted")
	}
	if _, err := Report(db, "node", time.Now(), 1, "", "365d"); err == nil {
		t.Fatal("invalid span accepted")
	}
	s := sample(1, 1, 1)
	nan := math.NaN()
	s.MemoryPercent = &nan
	if err := Record(db, "node", time.Now(), s); err == nil {
		t.Fatal("invalid gauge accepted")
	}
	if err := Record(db, "node", time.Now(), sample(1, math.MaxUint64, 0)); err == nil {
		t.Fatal("out of range counter accepted")
	}
	if share(math.MaxInt64, 86400000, 172800000) != math.MaxInt64/2 {
		t.Fatal("counter precision lost")
	}
}

func TestRePairBaseline(t *testing.T) {
	db := testDB(t)
	ts := at("2025-03-15T00:00:00Z")
	put(t, db, ts, sample(1, 10, 20))
	put(t, db, ts.Add(time.Minute), sample(2, 20, 60))
	if err := ResetBaseline(db, "node"); err != nil {
		t.Fatal(err)
	}
	put(t, db, ts.Add(time.Hour), sample(1, 6000, 8000))
	put(t, db, ts.Add(time.Hour*2), sample(2, 6015, 8100))
	r := read(t, db, ts.Add(2*time.Hour))
	if r.Lifetime.RXBytes != 25 || r.Lifetime.TXBytes != 140 || r.Lifetime.Samples != 4 || r.Gaps != 2 || r.Restarts != 0 {
		t.Fatalf("baseline lost: %+v %+v", r.Lifetime, r.Health)
	}
	current, err := Current(db, "node", ts.Add(2*time.Hour), 31, "Asia/Singapore")
	if err != nil || !reflect.DeepEqual(current, r.Current) {
		t.Fatalf("unexpected quota: %v %+v / %+v", err, current, r.Current)
	}
}

func TestAccepted(t *testing.T) {
	db := testDB(t)
	ts := at("2025-05-15T12:00:00Z")
	s := sample(1, 0, 0)
	if ok, err := RecordAccepted(db, "node", ts, s); err != nil || !ok {
		t.Fatal("first report", err)
	}
	if ok, err := RecordAccepted(db, "node", ts.Add(time.Second), s); err != nil || ok {
		t.Fatal("duplicate", err)
	}
	next := sample(1, 0, 0)
	next.ProcessID = "proc2"
	if ok, err := RecordAccepted(db, "node", ts.Add(2*time.Second), next); err != nil || !ok {
		t.Fatal("new process", err)
	}
	if ok, err := RecordAccepted(db, "node", ts.Add(3*time.Second), s); err != nil || ok {
		t.Fatal("retired", err)
	}
}

func TestFreshnessWindow(t *testing.T) {
	db := testDB(t)
	ts := at("2025-05-15T12:00:00Z")
	put(t, db, ts, sample(1, 100, 200))
	if r := read(t, db, ts.Add(74*time.Second)); r.CoveragePercent != 100 {
		t.Fatal("fresh sample discarded")
	}
	now := ts.Add(75 * time.Second)
	if r := read(t, db, now); r.CoveragePercent != 0 || r.AvailabilityPercent != nil {
		t.Fatal("missing telemetry counted as known")
	}
	put(t, db, now, sample(2, 140, 250))
	if r := read(t, db, now); r.Gaps != 1 || !r.Current.Estimated || r.Current.RXBytes != 40 {
		t.Fatal("missing interval not detected")
	}
}

func TestMissingMidnight(t *testing.T) {
	db := testDB(t)
	r, err := Report(db, "node", at("2018-11-04T12:00:00Z"), 4, "America/Sao_Paulo", "24h")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Today.Start.Equal(at("2018-11-04T03:00:00Z")) || r.Today.End.Sub(r.Today.Start) != 23*time.Hour || r.Current.Start != r.Today.Start {
		t.Fatalf("skipped midnight: %+v %+v", r.Today, r.Current)
	}
}
