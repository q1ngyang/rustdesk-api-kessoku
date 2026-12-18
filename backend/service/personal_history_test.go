package service

import (
	"context"
	"errors"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/starrycontrol"
	"gorm.io/gorm"
	"testing"
	"time"
)

func TestHistoryOnlyForSignedInParticipants(t *testing.T) {
	db := securityAuditDatabase(t, true)
	if err := db.AutoMigrate(&model.Peer{}, &model.AddressBook{}, &model.NativeAuditReceipt{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	users := []model.User{{Username: "sender", Status: model.COMMON_STATUS_ENABLE, AuthVersion: 2}, {Username: "recipient", Status: model.COMMON_STATUS_ENABLE, AuthVersion: 2}}
	if err := db.Create(&users).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	ps := AllService.PeerService
	for i, id := range []string{"1234567", "7654321", "7777777"} {
		if err := ps.BindRegistryIdentity(id, "cloned", 0); err != nil {
			t.Fatal(err)
		}
		if i > 1 {
			continue
		}
		if err := ps.BindLoginIdentity(id, "cloned", users[i].Id); err != nil {
			t.Fatal(err)
		}
		tok := model.UserToken{DeviceId: id, DeviceUuid: "cloned", UserId: users[i].Id, Client: model.LoginLogClientNative, AuthVersion: 2, IssuedAt: now - 5, ExpiredAt: now + 900}
		if err := db.Create(&tok).Error; err != nil {
			t.Fatal(err)
		}
	}
	filter := func(s string) *model.PeerList { return ps.List(1, 20, func(tx *gorm.DB) { FilterPeerAccess(tx, s) }) }
	if result := filter(""); result.Total != 3 || !result.Peers[0].SignedIn || !result.Peers[1].SignedIn || result.Peers[2].SignedIn {
		t.Fatal("wrong login state", result)
	}
	if guests := filter("guest"); guests.Total != 1 || guests.Peers[0].Id != "7777777" {
		t.Fatal("guest list", guests)
	}
	sender, recipient := users[0].Id, users[1].Id
	if err := db.Create(&model.AddressBook{UserId: sender, Id: "7654321", Alias: "Laptop"}).Error; err != nil {
		t.Fatal(err)
	}
	report := func(n int, kind int) {
		r := &model.AuditConn{Action: model.AuditActionNew, PeerId: "7654321", Uuid: "cloned"}
		r.ConnId = int64(n)
		if err := AllService.AuditService.RecordNativeConnection(ctx, r, "", nil); err != nil {
			t.Fatal(err)
		}
		r.Action = "update"
		r.FromPeer = "1234567"
		r.Type = kind
		if err := AllService.AuditService.RecordNativeConnection(ctx, r, "", nil); err != nil {
			t.Fatal(err)
		}
	}
	report(1, 0)
	report(2, 1)
	report(3, 0)
	page := func(uid uint, dir, search string) PersonalPage {
		p, err := PersonalHistory(ctx, uid, HistoryQuery{Page: 1, Size: 10, Direction: dir, Search: search})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := page(sender, "sent", "Laptop"); p.Total != 2 || !p.List[0].Sent || p.List[0].Alias != "Laptop" || !p.List[0].Saved {
		t.Fatal("missing outgoing", p)
	}
	if p := page(recipient, "received", ""); p.Total != 2 || p.List[0].Sent || p.List[0].Alias != "" || p.List[0].RemoteID != "1234567" {
		t.Fatal("wrong recipient", p)
	}
	if page(sender, "received", "").Total != 0 || page(914, "", "").Total != 0 || page(recipient, "", "Laptop").Total != 0 {
		t.Fatal("cross-account history")
	}
	recent, err := RecentDevices(ctx, sender)
	if err != nil || len(recent) != 1 || recent[0].ID != "7654321" || recent[0].Alias != "Laptop" {
		t.Fatal(recent, err)
	}
	if items, err := RecentDevicesForClient(ctx, sender, "7654321"); err != nil || len(items) != 0 {
		t.Fatal("current client listed as its own target", items, err)
	}
	if items, err := RecentDevicesForClient(ctx, sender, "1234567"); err != nil || len(items) != 1 || items[0].ID != "7654321" {
		t.Fatal("other devices lost their recent target", items, err)
	}
	if recent, err := RecentDevices(ctx, recipient); err != nil || len(recent) > 0 {
		t.Fatal("incoming exposed", recent, err)
	}
	if !RecentSync(ctx, sender) || SetRecentSync(ctx, sender, false) != nil || RecentSync(ctx, sender) || !RecentSync(ctx, recipient) {
		t.Fatal("sync preference not private")
	}
	if err := db.Model(&model.UserToken{}).Where("user_id = ?", sender).UpdateColumn("revoked_at", now).Error; err != nil {
		t.Fatal(err)
	}
	report(4, 0)
	if err := AllService.AuditService.RecordNativeFile(ctx, &model.AuditFile{PeerId: "7654321", Uuid: "cloned", FromPeer: "1234567", FromName: "Client"}, "", nil); err != nil {
		t.Fatal(err)
	}
	if filter("guest").Total != 2 || page(sender, "", "").Total != 2 || page(recipient, "", "").Total != 3 {
		t.Fatal("stale assignment used after logout")
	}
	if err := db.Model(&model.Peer{}).Where("id = ?", "7654321").UpdateColumn("user_id", 914).Error; err != nil {
		t.Fatal(err)
	}
	if page(914, "", "").Total != 0 || page(recipient, "", "").Total != 3 {
		t.Fatal("ownership changed the past")
	}
	conns := AllService.AuditService.AuditConnList(1, 10, nil).AuditConns
	files := AllService.AuditService.AuditFileList(1, 10, nil).AuditFiles
	if len(conns) != 4 || len(files) != 1 || conns[0].ControllerUsername != "" || conns[0].ControlledUsername != "recipient" || conns[1].ControllerUsername != "sender" || files[0].ControllerUsername != "" || files[0].ControlledUsername != "recipient" || files[0].FromName != "Client" {
		t.Fatal("audit changed after reassignment or used a stale login")
	}
}

type accessStub struct {
	starrycontrol.ServerControlProvider
	id          string
	unavailable bool
	calls       int
	reads       int
}

func (s *accessStub) PeerState(ctx context.Context, id, uuid string) (starrycontrol.PeerState, error) {
	s.reads++
	meta, ok := starrycontrol.MetadataFromContext(ctx)
	if !ok || !meta.Service || meta.RequestID == "" || id != "98765" || uuid != "uuid" || s.unavailable {
		return starrycontrol.PeerState{}, starrycontrol.ErrUnavailable
	}
	return starrycontrol.PeerState{InstanceID: s.id, State: "ready", Transport: "native", Mode: "compat"}, nil
}

func (s *accessStub) SetPeerAccess(ctx context.Context, in starrycontrol.PeerAccessInput) (starrycontrol.PeerAccessResult, error) {
	meta, ok := starrycontrol.MetadataFromContext(ctx)
	s.calls++
	if !ok || !meta.Service || s.unavailable {
		return starrycontrol.PeerAccessResult{}, starrycontrol.ErrUnavailable
	}
	return starrycontrol.PeerAccessResult{InstanceID: s.id, Registered: true, Blocked: in.Blocked}, nil
}
func TestPeerAccessAcknowledgementsAndRetry(t *testing.T) {
	db := securityAuditDatabase(t, true)
	if err := db.AutoMigrate(&model.Peer{}, &model.PeerPresenceLease{}, &model.AdminResourceScope{}); err != nil {
		t.Fatal(err)
	}
	ps := AllService.PeerService
	if err := ps.BindRegistryIdentity("98765", "uuid", 0); err != nil {
		t.Fatal(err)
	}
	row := ps.FindById("98765")
	actor := &model.User{Role: model.UserRoleSuperAdmin}
	actor.Id = 32
	ctx := context.Background()
	a, b := &accessStub{id: "instance-1"}, &accessStub{id: "instance-2", unavailable: true}
	control := AllService.StarryControlService
	control.instances = nil
	if p, err := ps.ChangeAccess(ctx, actor, "", row.RowId, true); !errors.Is(err, ErrPeerAccessPending) || !p.AccessIncomplete || p.NetworkPending || p.NetworkBlocked || p.NetworkDesired {
		t.Fatal("no target must not lock device", p, err)
	}
	control.instances = map[string]ServerControlInstance{"local": {ID: "local", Enabled: true, expectedID: "instance-1"}, "extra": {ID: "extra", Enabled: true, expectedID: "instance-2"}}
	control.providers = map[string]starrycontrol.ServerControlProvider{"local": a, "extra": b}
	if _, err := ps.AccessState(ctx, &model.User{Role: model.UserRoleUser}, row.RowId); err == nil || a.reads+b.reads != 0 {
		t.Fatal("out-of-scope query")
	}
	states, err := ps.AccessState(ctx, actor, row.RowId)
	if err != nil || states["local"].State != "ready" || states["local"].InstanceID != "local" || states["extra"].State != "unavailable" || a.calls+b.calls != 0 {
		t.Fatal("partial read", states, err)
	}
	b.unavailable = false
	b.id = "instance-1"
	states, err = ps.AccessState(ctx, actor, row.RowId)
	if err != nil || states["extra"].State != "unavailable" {
		t.Fatal("wrong center", states, err)
	}
	b.id = "instance-2"
	b.unavailable = true
	if _, err := ps.ChangeAccess(ctx, &model.User{Role: model.UserRoleUser}, "", row.RowId, true); err == nil || a.calls > 0 {
		t.Fatal("unauthorized control")
	}
	p, err := ps.ChangeAccess(ctx, actor, "", row.RowId, true)
	if !errors.Is(err, ErrPeerAccessPending) || !p.NetworkPending || p.NetworkBlocked || p.AccessResults["local"] != "blocked" || p.AccessResults["extra"] != "unavailable" {
		t.Fatal("partial", p, err)
	}
	if err := ps.Delete(row); !errors.Is(err, ErrPeerIdentityConflict) {
		t.Fatal("pending delete", err)
	}
	b.unavailable = false
	p, err = ps.ChangeAccess(ctx, actor, "", row.RowId, true)
	if err != nil || p.NetworkPending || !p.NetworkBlocked {
		t.Fatal("retry", p, err)
	}
	if err := ps.BatchDelete([]uint{row.RowId}); !errors.Is(err, ErrPeerIdentityConflict) {
		t.Fatal("blocked delete", err)
	}
	p.PresenceOnlineUntil = time.Now().Unix() + 60
	if ps.IsOnlineAt(p, time.Now().Unix()) {
		t.Fatal("blocked peer incorrectly available")
	}
	a.id = "changed"
	p, err = ps.ChangeAccess(ctx, actor, "", row.RowId, false)
	if !errors.Is(err, ErrPeerAccessPending) || !p.NetworkPending || !p.NetworkBlocked {
		t.Fatal("wrong instance", p, err)
	}
	a.id = "instance-1"
	p, err = ps.ChangeAccess(ctx, actor, "", row.RowId, false)
	if err != nil || p.NetworkBlocked || p.NetworkPending {
		t.Fatal("unblock", p, err)
	}
	var count int64
	if err := db.Model(&model.AdminAuditEvent{}).Where("actor_user_id = ? AND result = ?", actor.Id, "success").Count(&count).Error; err != nil || count != 2 {
		t.Fatal("audit count", count, err)
	}
}

func TestWebAuditExactClose(t *testing.T) {
	db := securityAuditDatabase(t, true)
	const target = "7654321"
	const controller = "123456789"
	const session = "18446744073709551615"
	link := WebAuditConnectionID(target, controller, session)
	if link == 0 || WebAuditConnectionID(target, controller, "0") != 0 || WebAuditConnectionID(target, controller, "18446744073709551616") != 0 || WebAuditConnectionID(target, "321", session) != 0 {
		t.Fatal("unexpected link validation")
	}
	rows := []model.AuditConn{
		{PeerId: target, Uuid: "target", FromName: "Kessoku Web", FromPeer: controller, SessionId: session, ConnId: 13},
		{PeerId: target, Client: model.LoginLogClientWeb, UserId: 42, ConnId: link},
		{PeerId: target, Client: model.LoginLogClientWeb, UserId: 42, ConnId: WebAuditConnectionID(target, controller, "18446744073709551614")},
		{PeerId: target, Client: model.LoginLogClientWeb, UserId: 99, ConnId: WebAuditConnectionID(target, "123456788", session)},
		{PeerId: target, Client: model.LoginLogClientWeb, UserId: 99, ConnId: link, CloseTime: 100},
		{PeerId: "1000000", Client: model.LoginLogClientWeb, UserId: 99, ConnId: link},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	r := &model.AuditConn{PeerId: target, ConnId: 13, Action: model.AuditActionClose, Uuid: "other"}
	closeConn := func() error { return AllService.AuditService.RecordNativeConnection(context.Background(), r, "", nil) }
	if !errors.Is(closeConn(), ErrNativeAuditIdentity) {
		t.Fatal("wrong peer identity accepted")
	}
	r.Uuid = "target"
	for i := 0; i < 2; i++ {
		if err := closeConn(); err != nil {
			t.Fatal(err)
		}
	}
	var got []model.AuditConn
	if err := db.Order("id").Find(&got).Error; err != nil {
		t.Fatal(err)
	}
	if len(got) != len(rows) || got[0].CloseTime == 0 || got[1].CloseTime != got[0].CloseTime {
		t.Fatal("missing close")
	}
	for i := 2; i < len(rows); i++ {
		if rows[i].CloseTime != got[i].CloseTime {
			t.Fatalf("other connection %d was touched", i)
		}
	}
}
