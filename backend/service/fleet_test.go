package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestFleetAlertRetryAndScope(t *testing.T) {
	db, e := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "fleet.sqlite")), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	conn, _ := db.DB()
	defer conn.Close()
	if e := fleet.Migrate(db); e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{"A", "B"} {
		if e := db.Create(&fleet.Event{CenterID: id, Kind: "offline", Alert: true}).Error; e != nil {
			t.Fatal(e)
		}
	}
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got []map[string]any
		if e := json.NewDecoder(r.Body).Decode(&got); e != nil || len(got) != 1 || got[0]["center_id"] != "A" {
			t.Error("wrong alert batch")
		}
		calls++
		if calls == 1 {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	for i := range 3 {
		err := sendFleetAlerts(t.Context(), db, server.URL, []string{"A"}, server.Client().Transport)
		if (err != nil) != (i == 0) {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}
