package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/global"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
)

func TestLoginOptionsWireFormat(t *testing.T) {
	db := clientReportDatabase(t)
	if err := db.AutoMigrate(&model.Oauth{}); err != nil {
		t.Fatal(err)
	}
	oldWebSSO := global.Config.App.WebSso
	t.Cleanup(func() { global.Config.App.WebSso = oldWebSSO })
	global.Config.App.WebSso = false

	router := gin.New()
	router.GET("/api/login-options", (&Login{}).LoginOptions)
	checkOptions := func(t *testing.T, want []string) {
		t.Helper()
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/login-options", nil))
		var got []string
		if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if response.Code != http.StatusOK || !slices.Equal(got, want) {
			t.Errorf("login options = %d %q, want 200 %q", response.Code, got, want)
		}
	}
	t.Run("no providers", func(t *testing.T) {
		checkOptions(t, []string{"common-oidc/[]"})
	})
	t.Run("Web SSO only", func(t *testing.T) {
		global.Config.App.WebSso = true
		defer func() { global.Config.App.WebSso = false }()
		checkOptions(t, []string{`common-oidc/[{"name":"webauth"}]`, "oidc/webauth"})
	})
	if err := db.Create(&model.Oauth{Op: "example"}).Error; err != nil {
		t.Fatal(err)
	}
	t.Run("configured provider", func(t *testing.T) {
		checkOptions(t, []string{`common-oidc/[{"name":"example"}]`, "oidc/example"})
	})
	t.Run("provider plus Web SSO", func(t *testing.T) {
		global.Config.App.WebSso = true
		checkOptions(t, []string{`common-oidc/[{"name":"example"},{"name":"webauth"}]`, "oidc/example", "oidc/webauth"})
	})
}
