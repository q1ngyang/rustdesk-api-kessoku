package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
)

func TestClientGroupPagination(t *testing.T) {
	db := clientReportDatabase(t)
	if err := db.AutoMigrate(&model.Group{}, &model.DeviceGroup{}); err != nil {
		t.Fatal(err)
	}
	shared := model.Group{Type: model.GroupTypeShare, Name: "shared"}
	private := model.Group{Type: model.GroupTypeDefault, Name: "private"}
	for _, group := range []*model.Group{&shared, &private} {
		if err := db.Create(group).Error; err != nil {
			t.Fatal(err)
		}
	}
	users := []model.User{{Username: "first", GroupId: shared.Id}, {Username: "second", GroupId: shared.Id}, {Username: "private", GroupId: private.Id}}
	if err := db.Create(&users).Error; err != nil {
		t.Fatal(err)
	}
	// The peer's group falls outside the old unpaged lookup of 999 groups.
	groups := make([]model.DeviceGroup, 1001)
	for i := range groups {
		groups[i].Name = fmt.Sprintf("group-%d", i+1)
	}
	if err := db.CreateInBatches(&groups, 60).Error; err != nil {
		t.Fatal(err)
	}
	peers := []model.Peer{{Id: "one", UserId: users[0].Id}, {Id: "two", UserId: users[1].Id, GroupId: groups[1000].Id}, {Id: "private", UserId: users[2].Id}}
	if err := db.Create(&peers).Error; err != nil {
		t.Fatal(err)
	}
	admin := users[0]
	admin.Role = model.UserRoleSuperAdmin
	handler := &Group{}
	for _, tc := range []struct {
		name         string
		action       gin.HandlerFunc
		user         *model.User
		query        string
		total, count int
		key, value   string
	}{
		{"current page of shared users", handler.Users, &users[0], "current=2&pageSize=1", 2, 1, "name", "second"},
		{"page alias precedence", handler.Users, &users[0], "page=1&current=2&pageSize=1", 2, 1, "name", "first"},
		{"private user second page", handler.Users, &users[2], "current=2&pageSize=1", 1, 0, "", ""},
		{"only visible peers", handler.Peers, &users[0], "current=2&pageSize=1", 2, 1, "id", "two"},
		{"high peer group name", handler.Peers, &users[0], "page=2&pageSize=1", 2, 1, "device_group_name", "group-1001"},
		{"last device group page", handler.Device, &admin, "current=2&pageSize=1000", 1001, 1, "name", "group-1001"},
		{"unpaged legacy group query", handler.Device, &admin, "", 1001, 999, "name", "group-1"},
		{"empty page", handler.Device, &admin, "current=3&pageSize=1000", 1001, 0, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Set("curUser", tc.user)
			c.Request = httptest.NewRequest(http.MethodGet, "/?"+tc.query, nil)
			tc.action(c)
			var result struct {
				Total int
				Data  []map[string]interface{}
			}
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != 200 || result.Total != tc.total || result.Data == nil || len(result.Data) != tc.count {
				t.Fatalf("status=%d total=%d count=%d error=%v", w.Code, result.Total, len(result.Data), err)
			}
			if tc.key != "" && result.Data[0][tc.key] != tc.value {
				t.Fatalf("%s: got %v want %s", tc.key, result.Data[0][tc.key], tc.value)
			}
		})
	}
}
