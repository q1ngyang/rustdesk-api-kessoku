package fleetstats

import (
	"testing"
	"time"
)

func TestCycleBatch(t *testing.T) {
	db := testDB(t)
	now := time.Date(2026, 3, 9, 13, 0, 0, 0, time.UTC)
	for i, id := range []string{"one", "two", "other"} {
		if err := db.Create(&fleetBucket{NodeID: id, BucketMS: now.UnixMilli(), RX: uint64(i + 3), TX: 4, Samples: 2}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&fleetInterval{NodeID: "one", FromMS: now.Add(-2 * time.Hour).UnixMilli(), UntilMS: now.UnixMilli(), RX: 10, TX: 20}).Error; err != nil {
		t.Fatal(err)
	}
	got, err := CurrentBatch(db, []string{"one", "two", "none"}, now, 31, "Asia/Singapore")
	if err != nil || len(got) != 3 || got["one"].RXBytes != 13 || got["one"].TXBytes != 24 || !got["one"].Estimated || got["two"].RXBytes != 4 || got["two"].Samples != 2 || got["none"].Samples != 0 || got["one"].Start.Day() != 28 {
		t.Fatal(got, err)
	}
	if _, ok := got["other"]; ok {
		t.Fatal("other center included")
	}
}
