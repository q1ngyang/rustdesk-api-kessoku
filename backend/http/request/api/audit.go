package api

import (
	"encoding/json"
	"errors"
	"strconv"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/global"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
)

// Native session IDs are u64. Preserve their digits beyond float64 precision,
// while still accepting the numeric forms handled by older API versions.
type auditSessionID string

func (id *auditSessionID) UnmarshalJSON(data []byte) error {
	if _, err := strconv.ParseUint(string(data), 10, 64); err == nil {
		*id = auditSessionID(data)
		return nil
	} else if errors.Is(err, strconv.ErrRange) {
		return errors.New("session_id exceeds uint64")
	}
	var legacy float64
	if err := json.Unmarshal(data, &legacy); err != nil {
		return err
	}
	*id = auditSessionID(strconv.FormatFloat(legacy, 'f', -1, 64))
	return nil
}

type AuditConnForm struct {
	Nonce     string         `json:"nonce"`
	Action    string         `json:"action"`
	ConnId    int64          `json:"conn_id"`
	Id        string         `json:"id"`
	Peer      []string       `json:"peer"`
	Ip        string         `json:"ip"`
	SessionId auditSessionID `json:"session_id" swaggertype:"integer" format:"uint64"`
	Type      int            `json:"type"`
	Uuid      string         `json:"uuid"`
}

func (a *AuditConnForm) ToAuditConn() *model.AuditConn {
	fp := ""
	fn := ""
	if len(a.Peer) >= 1 {
		fp = a.Peer[0]
		if len(a.Peer) == 2 {
			fn = a.Peer[1]
		}
	}
	ssid := string(a.SessionId)
	if ssid == "" {
		ssid = "0"
	}
	return &model.AuditConn{
		Action:    a.Action,
		ConnId:    a.ConnId,
		PeerId:    a.Id,
		FromPeer:  fp,
		FromName:  fn,
		Ip:        a.Ip,
		SessionId: ssid,
		Type:      a.Type,
		Uuid:      a.Uuid,
	}
}

type AuditFileForm struct {
	Nonce  string `json:"nonce"`
	Id     string `json:"id"`
	Info   string `json:"info"`
	IsFile bool   `json:"is_file"`
	Path   string `json:"path"`
	PeerId string `json:"peer_id"`
	Type   int    `json:"type"`
	Uuid   string `json:"uuid"`
}
type AuditFileInfo struct {
	Ip   string `json:"ip"`
	Name string `json:"name"`
	Num  int    `json:"num"`
}

func (a *AuditFileForm) ToAuditFile() *model.AuditFile {
	fi := &AuditFileInfo{}
	err := json.Unmarshal([]byte(a.Info), fi)
	if err != nil {
		global.Logger.Warn("ToAuditFile", err)
	}

	return &model.AuditFile{
		PeerId:   a.Id,
		Info:     a.Info,
		IsFile:   a.IsFile,
		FromPeer: a.PeerId,
		Path:     a.Path,
		Type:     a.Type,
		Uuid:     a.Uuid,
		FromName: fi.Name,
		Ip:       fi.Ip,
		Num:      fi.Num,
	}
}
