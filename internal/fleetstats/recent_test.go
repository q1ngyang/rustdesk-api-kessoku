package fleetstats

import (
	"testing"
	"time"
)

func TestRecentTrafficAcrossBillingDates(t *testing.T) {
	db := testDB(t)
	now := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)
	start := now.Add(-30 * 24 * time.Hour)
	for _, id := range []string{"first", "sixteenth", "other"} {
		for _, at := range []time.Time{start.Add(-step), start, now.Add(-time.Hour), now.Add(step)} {
			if e := db.Create(&fleetBucket{NodeID: id, BucketMS: at.UnixMilli(), RX: 30, TX: 15, Samples: 1}).Error; e != nil {
				t.Fatal(e)
			}
		}
	}
	gap := fleetInterval{NodeID: "first", FromMS: start.Add(-time.Hour).UnixMilli(), UntilMS: start.Add(time.Hour).UnixMilli(), RX: 20, TX: 40}
	if e := db.Create(&gap).Error; e != nil {
		t.Fatal(e)
	}
	rows, e := Last30DaysBatch(db, []string{"first", "sixteenth", "empty"}, now)
	if e != nil || len(rows) != 3 || rows["other"].Samples != 0 || rows["empty"].Samples != 0 {
		t.Fatal(rows, e)
	}
	a, b := rows["first"], rows["sixteenth"]
	if a.RXBytes != 70 || a.TXBytes != 50 || !a.Estimated || b.RXBytes != 60 || b.TXBytes != 30 || b.Estimated || !a.Start.Equal(start) || !b.Start.Equal(start) {
		t.Fatal(a, b)
	}
	current, e := CurrentBatch(db, []string{"first"}, now, 1, "UTC")
	if e != nil || current["first"].RXBytes != 30 {
		t.Fatal("changed month metrics", current, e)
	}
	rows, e = Last30DaysBatch(db, []string{"sixteenth"}, now.Add(5*time.Minute))
	if e != nil || rows["sixteenth"].RXBytes != 50 || rows["sixteenth"].TXBytes != 25 || !rows["sixteenth"].Estimated {
		t.Fatal(rows, e)
	}
}
