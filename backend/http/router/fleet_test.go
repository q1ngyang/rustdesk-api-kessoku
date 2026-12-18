package router

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/config"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/global"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/controller/admin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/service"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/internal/fleet"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRelayEnrollmentHTTP(t *testing.T) {
	prev, db, cfg := service.AllService, global.DB, global.Config
	defer func() { service.AllService, global.DB, global.Config = prev, db, cfg }()
	service.AllService = &service.Service{UserService: &service.UserService{}}
	var err error
	global.DB, err = gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "fleet.sqlite")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	con, _ := global.DB.DB()
	defer con.Close()
	if err = fleet.Migrate(global.DB); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	global.Config.ServerControl = config.ServerControl{ReadOnly: true, Instances: []config.StarryInstance{{Enabled: true, ID: "local", ExpectedInstanceID: id}}}
	g := gin.New()
	g.POST("/api/fleet/v1/report", admin.FleetReport)
	group := g.Group("/api/admin", func(c *gin.Context) {
		c.Set("curUser", &model.User{IdModel: model.IdModel{Id: 2}, Role: model.UserRoleSuperAdmin})
	})
	ServerControlBind(group)
	call := func(path string, data []byte, sig string, status int) []byte {
		t.Helper()
		method := "GET"
		if data != nil {
			method = "POST"
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Starry-Signature", sig)
		rec := httptest.NewRecorder()
		g.ServeHTTP(rec, req)
		if rec.Code != status || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s expected %d got %d", path, status, rec.Code)
		}
		return rec.Body.Bytes()
	}
	const root = "/api/admin/server-control/v1/instances/local/fleet"
	const report = "/api/fleet/v1/report"
	create := []byte(`{"name":"Relay","address":"192.0.2.3","features":["native","metrics"],"reset_day":31,"timezone":"Asia/Singapore","revision":0}`)
	call(root+"/nodes", create, "", 403)
	global.Config.ServerControl.Instances[0].FleetEnabled = true
	var invited struct {
		Data fleet.Result `json:"data"`
	}
	if e := json.Unmarshal(call(root+"/nodes", create, "", 200), &invited); e != nil {
		t.Fatal(e)
	}
	o := invited.Data
	if o.Code == "" || o.Node.ResetDay != 31 || !strings.HasPrefix(o.Code, id+"."+o.Node.ID+".1.") {
		t.Fatal("registration")
	}
	call(root+"/nodes", create, "", 409)
	pub, private, _ := ed25519.GenerateKey(nil)
	msg := map[string]any{"center_id": id, "node_id": o.Node.ID, "generation": 1, "timestamp": time.Now().Unix(), "counter": 1, "code": o.Code, "public_key": base64.StdEncoding.EncodeToString(pub), "version": "1.4.0"}
	body, _ := json.Marshal(msg)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(private, append([]byte(fleet.Domain), body...)))
	call(report, body, "", 403)
	result := call(report, body, sig, 200)
	if !bytes.Contains(result, []byte(`"state":"checking"`)) || bytes.Contains(result, []byte(o.Code)) {
		t.Fatal("pair state")
	}
	call(report, body, sig, 403)
	v := call(root, nil, "", 200)
	if bytes.Contains(v, []byte(o.Code)) || bytes.Contains(v, []byte(msg["public_key"].(string))) {
		t.Fatal("private response")
	}
	call(root+"/nodes/"+o.Node.ID+"/stats?span=90d", nil, "", 200)
	call(root+"/nodes/"+o.Node.ID+"/action", []byte(`{"revision":2,"action":"delete"}`), "", 200)
	delete(msg, "code")
	msg["counter"] = 2
	body, _ = json.Marshal(msg)
	sig = base64.StdEncoding.EncodeToString(ed25519.Sign(private, append([]byte(fleet.Domain), body...)))
	call(report, body, sig, 403)
}
