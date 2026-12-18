package service

import (
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/config"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model/custom_types"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"path/filepath"
	"testing"
	"time"
)

func TestOperationsAcrossServices(t *testing.T) {
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	db, e := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "audit.db")), &gorm.Config{})
	check(e)
	sqlDB, e := db.DB()
	check(e)
	defer sqlDB.Close()
	prior := DB
	DB = db
	defer func() { DB = prior }()
	check(fleet.Migrate(db))
	check(db.AutoMigrate(&model.User{}, &model.AdminAuditEvent{}))
	s := auditedControlService(nil, false)
	s.config.Instances = []config.StarryInstance{{ID: "starry-1", ExpectedInstanceID: "one", Enabled: true, FleetEnabled: true}}
	operator := model.User{Username: "deskadmin", Nickname: "Operator"}
	check(db.Create(&operator).Error)
	now := time.Now().UTC().Truncate(time.Second)
	for _, item := range []string{"*", "starry-1", "other"} {
		record := model.AdminAuditEvent{ActorUserID: operator.Id, TargetID: item, TargetType: "starry_instance", Action: "server_control.status", Metadata: custom_types.AutoJson("{}")}
		record.CreatedAt = custom_types.AutoTime(now)
		check(db.Create(&record).Error)
	}
	node := fleet.Node{ID: "relay-1", CenterID: "one", State: "active"}
	node.Name = "Osaka"
	node.Features = []string{"logs"}
	check(db.Create(&node).Error)
	check(db.Create(&[]fleet.Event{{CenterID: "one", NodeID: node.ID, Actor: operator.Id, At: now, Kind: "drain"}, {CenterID: "one", At: now, Kind: "route_default"}, {CenterID: "other", NodeID: "relay-2", At: now, Kind: "deny"}}).Error)
	for source, count := range map[string]int{"": 4, "kessoku": 1, "starry": 2, "relay": 1} {
		page, e := s.operationPage(db, 1, 10, CreatedAtRange{}, source, "starry-1")
		check(e)
		if len(page.Events) != count || page.Total != int64(count) {
			t.Fatalf("%s total %d events %d", source, page.Total, len(page.Events))
		}
		for _, item := range page.Events {
			if item.ActorUserID > 0 && item.ActorUsername != "deskadmin" || item.Component == "relay" && item.TargetName != "Osaka" || item.Component == "" {
				t.Fatal(item)
			}
		}
	}
	page, e := s.operationPage(db, 2, 1, CreatedAtRange{}, "", "starry-1")
	check(e)
	if len(page.Events) != 1 || page.Total != 4 || page.Events[0].Component != "relay" {
		t.Fatal(page)
	}
	later := now.Add(time.Hour)
	page, e = s.operationPage(db, 1, 10, CreatedAtRange{From: &later}, "", "starry-1")
	check(e)
	if page.Total != 0 {
		t.Fatal("date range ignored")
	}
	for _, action := range []string{"peer.access.block", "peer.access.allow", "peer.other"} {
		check(db.Create(&model.AdminAuditEvent{ActorUserID: operator.Id, TargetType: "peer", TargetID: "17", Action: action, Metadata: custom_types.AutoJson(`{"device_id":"234567891"}`)}).Error)
	}
	page, e = s.operationPage(db, 1, 10, CreatedAtRange{}, "kessoku", "starry-1")
	check(e)
	if page.Total != 3 {
		t.Fatal("other admin events must stay private", page.Total)
	}
	for _, item := range page.Events {
		if item.TargetType == "peer" && (item.TargetName != "234567891" || item.ActorUsername != "deskadmin") {
			t.Fatal(item)
		}
	}
	check(db.Create(&fleet.Log{NodeID: node.ID, At: now, Lines: []string{"service ready"}}).Error)
	logs, e := s.relayLog("starry-1", "relay:relay-1", 20)
	check(e)
	if len(logs.Entries) != 1 || !logs.Source.Available {
		t.Fatal(logs)
	}
	if _, e = s.relayLog("elsewhere", "relay:relay-1", 20); e == nil {
		t.Fatal("cross center access")
	}
	check(db.Model(&node).Update("state", "deleted").Error)
	if _, e = s.relayLog("starry-1", "relay:relay-1", 20); e == nil {
		t.Fatal("deleted node visible")
	}
}
