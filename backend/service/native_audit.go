package service

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"gorm.io/gorm"
)

var ErrNativeAuditConflict = errors.New("audit nonce was used for a different report")

var ErrNativeAuditIdentity = errors.New("connection audit belongs to a different device identity")

func nativeAuditDigest(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

// Commit the nonce and its effect together so losing the HTTP acknowledgement
// or restarting a server cannot result in a second audit record.
func storeNativeAudit(ctx context.Context, kind, peer, identity, nonce string, body []byte, write func(*gorm.DB) error) error {
	db := DB.WithContext(ctx)
	if nonce == "" {
		return write(db)
	}
	now := time.Now().Unix()
	if err := db.Where("expires_at <= ?", now).Delete(&model.NativeAuditReceipt{}).Error; err != nil {
		return err
	}
	receipt := model.NativeAuditReceipt{
		KeyDigest:  nativeAuditDigest([]byte(kind + "\x00" + peer + "\x00" + identity + "\x00" + nonce)),
		BodyDigest: nativeAuditDigest(body),
		ExpiresAt:  now + int64(5*time.Minute/time.Second),
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&receipt).Error; err != nil {
			return err
		}
		return write(tx)
	})
	if err == nil {
		return nil
	}
	// Read after rollback: PostgreSQL cannot query a transaction in which an
	// insert violated a unique constraint. Only a committed receipt counts.
	var previous model.NativeAuditReceipt
	if e := db.Where("key_digest = ? AND expires_at > ?", receipt.KeyDigest, now).Take(&previous).Error; e != nil {
		return err
	}
	if previous.BodyDigest != receipt.BodyDigest {
		return ErrNativeAuditConflict
	}
	return nil
}

// WebAuditConnectionID gives the two reports a shared non-secret connection
// number. The browser's private close receipt stays independent. No matching
// by IP, device name or approximate time, even for simultaneous sessions.
func WebAuditConnectionID(target, controller, wire string) int64 {
	id, err := strconv.ParseUint(controller, 10, 32)
	if err != nil || id < 100000000 || id > 999999999 || len(controller) != 9 || target == "" {
		return 0
	}
	n, err := strconv.ParseUint(wire, 10, 64)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != wire {
		return 0
	}
	digest := sha256.Sum256([]byte("web-audit-v1\x00" + target + "\x00" + controller + "\x00" + wire))
	return int64(binary.BigEndian.Uint64(digest[:8]) & ((1 << 63) - 1))
}

func (as *AuditService) RecordNativeConnection(ctx context.Context, report *model.AuditConn, nonce string, body []byte) error {
	return storeNativeAudit(ctx, "conn", report.PeerId, report.Uuid, nonce, body, func(tx *gorm.DB) error {
		if report.Action == model.AuditActionNew {
			if err := captureParticipants(tx, report, time.Now()); err != nil {
				return err
			}
			return tx.Create(report).Error
		}
		var existing model.AuditConn
		err := tx.Where("peer_id = ? AND conn_id = ? AND client = ?", report.PeerId, report.ConnId, "").Order("id DESC").Take(&existing).Error
		if nonce == "" && errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if existing.Uuid != report.Uuid {
			return ErrNativeAuditIdentity
		}
		if report.Action == model.AuditActionClose {
			closed := time.Now().Unix()
			if existing.CloseTime != 0 {
				closed = existing.CloseTime
			}
			if err := tx.Model(&existing).Where("close_time = 0").Update("close_time", closed).Error; err != nil {
				return err
			}
			// A browser process can exit before its keepalive request is delivered.
			// Use only the already-authorized target's matching session to close it.
			if existing.FromName == "Kessoku Web" && existing.Type == 0 {
				if link := WebAuditConnectionID(existing.PeerId, existing.FromPeer, existing.SessionId); link > 0 {
					return tx.Model(&model.AuditConn{}).Where("peer_id = ? AND conn_id = ? AND client = ? AND user_id > 0 AND close_time = 0", existing.PeerId, link, model.LoginLogClientWeb).Update("close_time", closed).Error
				}
			}
			return nil
		}
		// Keep the first authenticated pair immutable across retries and late reports.
		if existing.FromPeer != "" || report.FromPeer == "" || existing.CloseTime != 0 {
			return nil
		}
		report.ControlledIP = existing.ControlledIP
		if err := captureParticipants(tx, report, time.Time(existing.CreatedAt)); err != nil {
			return err
		}
		return tx.Model(&existing).Where("from_peer = '' AND close_time = 0").Updates(map[string]any{
			"from_peer": report.FromPeer, "from_name": report.FromName, "session_id": report.SessionId, "type": report.Type,
			"controller_username": report.ControllerUsername, "controlled_username": report.ControlledUsername, "controlled_ip": report.ControlledIP,
			"initiator_id": report.InitiatorID, "recipient_id": report.RecipientID, "initiator_device": report.InitiatorDevice, "recipient_device": report.RecipientDevice,
		}).Error
	})
}

func (as *AuditService) RecordNativeFile(ctx context.Context, report *model.AuditFile, nonce string, body []byte) error {
	return storeNativeAudit(ctx, "file", report.PeerId, report.Uuid, nonce, body, func(tx *gorm.DB) error {
		endpoints := &model.AuditConn{PeerId: report.PeerId, Uuid: report.Uuid, FromPeer: report.FromPeer, FromName: report.FromName, Type: 1}
		if err := captureParticipants(tx, endpoints, time.Now()); err != nil {
			return err
		}
		report.ControllerUsername = endpoints.ControllerUsername
		report.ControlledUsername = endpoints.ControlledUsername
		report.ControlledIP = endpoints.ControlledIP
		return tx.Create(report).Error
	})
}
