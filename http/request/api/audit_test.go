package api

import (
	"encoding/json"
	"testing"
)

func TestAuditSessionIDWireCompatibility(t *testing.T) {
	for body, want := range map[string]string{
		"{}":                                  "0",
		`{"session_id":null}`:                 "0",
		`{"session_id":2e3}`:                  "2000",
		`{"session_id":10.5}`:                 "10.5",
		`{"session_id":18446744073709551615}`: "18446744073709551615",
	} {
		var form AuditConnForm
		if err := json.Unmarshal([]byte(body), &form); err != nil || form.ToAuditConn().SessionId != want {
			t.Errorf("%s: got %s, err %v", body, form.ToAuditConn().SessionId, err)
		}
	}
	for _, body := range []string{`{"session_id":"1"}`, `{"session_id":1e400}`, `{"session_id":18446744073709551616}`} {
		var form AuditConnForm
		if err := json.Unmarshal([]byte(body), &form); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
}
