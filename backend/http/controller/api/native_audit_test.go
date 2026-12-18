package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
)

func postNativeAudit(path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest("POST", "/api/audit/"+path, strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	if path == "conn" {
		(&Audit{}).AuditConn(ctx)
	} else {
		(&Audit{}).AuditFile(ctx)
	}
	return rec
}

func TestNativeAuditDelivery(t *testing.T) {
	db := clientReportDatabase(t)
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	if err := db.Create(&model.Peer{Id: "desk", Uuid: "device", IdentitySource: model.PeerIdentitySourceStarry}).Error; err != nil {
		t.Fatal(err)
	}
	const open = `{"nonce":"A","uuid":"device","id":"desk","conn_id":7,"action":"new"}`
	const update = `{"nonce":"B","uuid":"device","id":"desk","conn_id":7,"peer":["controller","name"],"session_id":18446744073709551613}`
	const closeBody = `{"nonce":"C","uuid":"device","id":"desk","conn_id":7,"action":"close"}`
	const file = `{"nonce":"A","uuid":"device","id":"desk","path":"document.txt","info":"{}"}`
	check := func(path, body string, code int, empty bool) {
		t.Helper()
		r := postNativeAudit(path, body)
		if r.Code != code || (r.Body.Len() == 0) != empty {
			t.Fatalf("%s: status=%d response=%q, want %d empty=%v", path, r.Code, r.Body.String(), code, empty)
		}
	}
	check("conn", strings.Replace(open, "device", "different", 1), 400, false)
	check("conn", open, 200, true)
	check("conn", open, 200, true)
	check("conn", strings.Replace(open, "7", "8", 1), 409, false)
	check("conn", strings.Replace(update, `"conn_id":7`, `"conn_id":8`, 1), 503, false)
	check("conn", update, 200, true)
	check("conn", update, 200, true)
	check("conn", closeBody, 200, true)
	var row model.AuditConn
	if err := db.First(&row).Error; err != nil || row.SessionId != "18446744073709551613" || row.FromPeer != "controller" || row.CloseTime == 0 {
		t.Fatalf("updated connection: %+v, %v", row, err)
	}
	if err := db.Model(&row).Update("close_time", 123).Error; err != nil {
		t.Fatal(err)
	}
	check("conn", closeBody, 200, true)
	if err := db.First(&row).Error; err != nil || row.CloseTime != 123 {
		t.Fatalf("duplicate close changed completion: %+v, %v", row, err)
	}
	if err := db.Model(&row).Update("uuid", "previous-device").Error; err != nil {
		t.Fatal(err)
	}
	check("conn", strings.Replace(closeBody, `"C"`, `"D"`, 1), 400, false)
	if err := db.Exec("CREATE TRIGGER fixture_write_fault BEFORE INSERT ON audit_files BEGIN SELECT RAISE(ABORT, 'fixture unavailable'); END").Error; err != nil {
		t.Fatal(err)
	}
	check("file", file, 503, false)
	if err := db.Exec("DROP TRIGGER fixture_write_fault").Error; err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	replies := make(chan *httptest.ResponseRecorder, 6)
	for i := 0; i < cap(replies); i++ {
		wg.Add(1)
		go func() { defer wg.Done(); replies <- postNativeAudit("file", file) }()
	}
	wg.Wait()
	close(replies)
	for r := range replies {
		if r.Code != http.StatusOK || r.Body.Len() != 0 {
			t.Fatalf("simultaneous retry: %d %q", r.Code, r.Body.String())
		}
	}
	check("file", strings.Replace(file, "document.txt", "other.txt", 1), 409, false)
	for _, entity := range []any{&model.AuditConn{}, &model.AuditFile{}} {
		var n int64
		if err := db.Model(entity).Count(&n).Error; err != nil || n != 1 {
			t.Fatalf("%T count %d, err %v", entity, n, err)
		}
	}
	r := postNativeAudit("file", strings.Replace(file, `"nonce":"A",`, "", 1))
	if r.Code != 200 || !strings.Contains(r.Body.String(), `"code":0`) {
		t.Fatalf("legacy file response %d %q", r.Code, r.Body.String())
	}
	if err := db.Exec("UPDATE native_audit_receipts SET expires_at = 1").Error; err != nil {
		t.Fatal(err)
	}
	check("file", strings.Replace(file, "document.txt", "next.txt", 1), 200, true)
	var receipts int64
	if err := db.Table("native_audit_receipts").Count(&receipts).Error; err != nil || receipts != 1 {
		t.Fatalf("expiry cleanup: count %d, err %v", receipts, err)
	}
}
