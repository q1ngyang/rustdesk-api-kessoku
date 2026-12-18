package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	request "github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/request/api"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/http/response"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/service"
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/utils"
)

type Audit struct {
}

// AuditConn
// @Tags 审计
// @Summary 审计连接
// @Description 审计连接
// @Accept  json
// @Produce  json
// @Param body body request.AuditConnForm true "审计连接"
// @Success 200 {string} string ""
// @Failure 400 {object} response.ErrorResponse "Invalid device or report"
// @Failure 409 {object} response.ErrorResponse "Nonce already used with a different report"
// @Failure 503 {object} response.ErrorResponse "Audit storage unavailable"
// @Router /audit/conn [post]
func (a *Audit) AuditConn(c *gin.Context) {
	af := &request.AuditConnForm{}
	body, err := bindNativeAudit(c, af)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	af.Id = utils.NormalizeRustDeskID(af.Id)
	if len(af.Peer) > 0 {
		af.Peer[0] = utils.NormalizeRustDeskID(af.Peer[0])
	}
	if !validAuditConnReport(af) || !peerReportIdentityMatches(c.Request.Context(), af.Id, af.Uuid) {
		response.Error(c, response.TranslateMsg(c, "ParamsError"))
		return
	}
	err = service.AllService.AuditService.RecordNativeConnection(c.Request.Context(), af.ToAuditConn(), af.Nonce, body)
	nativeAuditResponse(c, af.Nonce, err)
}

// AuditFile
// @Tags 审计
// @Summary 审计文件
// @Description 审计文件
// @Accept  json
// @Produce  json
// @Param body body request.AuditFileForm true "审计文件"
// @Success 200 {string} string ""
// @Failure 400 {object} response.ErrorResponse "Invalid device or report"
// @Failure 409 {object} response.ErrorResponse "Nonce already used with a different report"
// @Failure 503 {object} response.ErrorResponse "Audit storage unavailable"
// @Router /audit/file [post]
func (a *Audit) AuditFile(c *gin.Context) {
	aff := &request.AuditFileForm{}
	body, err := bindNativeAudit(c, aff)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	aff.Id = utils.NormalizeRustDeskID(aff.Id)
	aff.PeerId = utils.NormalizeRustDeskID(aff.PeerId)
	if !validAuditFileReport(aff) || !peerReportIdentityMatches(c.Request.Context(), aff.Id, aff.Uuid) {
		response.Error(c, response.TranslateMsg(c, "ParamsError"))
		return
	}
	err = service.AllService.AuditService.RecordNativeFile(c.Request.Context(), aff.ToAuditFile(), aff.Nonce, body)
	nativeAuditResponse(c, aff.Nonce, err)
}

func bindNativeAudit(c *gin.Context, report any) ([]byte, error) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxClientReportBytes)
	body, err := c.GetRawData()
	if err != nil {
		return nil, err
	}
	return body, binding.JSON.BindBody(body, report)
}

func nativeAuditResponse(c *gin.Context, nonce string, err error) {
	switch {
	case errors.Is(err, service.ErrNativeAuditIdentity):
		response.Error(c, response.TranslateMsg(c, "ParamsError"))
	case errors.Is(err, service.ErrNativeAuditConflict):
		c.JSON(http.StatusConflict, response.ErrorResponse{Error: err.Error()})
	case err != nil:
		c.JSON(http.StatusServiceUnavailable, response.ErrorResponse{Error: response.TranslateMsg(c, "OperationFailed")})
	case nonce != "":
		c.Status(http.StatusOK)
	default:
		response.Success(c, "")
	}
}

func peerReportIdentityMatches(ctx context.Context, peerID, uuid string) bool {
	if !boundedReportField(peerID, 128) || !boundedReportField(uuid, 256) {
		return false
	}
	peer, err := service.AllService.PeerService.ResolveReportIdentity(ctx, peerID, uuid)
	return err == nil && peer != nil && peer.RowId != 0 && peer.Uuid == uuid
}

func validAuditConnReport(form *request.AuditConnForm) bool {
	if form == nil || !boundedReportField(form.Id, 128) || !boundedReportField(form.Uuid, 256) || !boundedOptionalReportField(form.Nonce, 128) || form.ConnId <= 0 || len(form.Peer) > 2 {
		return false
	}
	if form.Action != model.AuditActionNew && form.Action != model.AuditActionClose && form.Action != "" {
		return false
	}
	if !boundedOptionalReportField(form.Ip, 128) {
		return false
	}
	for _, value := range form.Peer {
		if !boundedOptionalReportField(value, 512) {
			return false
		}
	}
	return true
}

func validAuditFileReport(form *request.AuditFileForm) bool {
	return form != nil && boundedOptionalReportField(form.Nonce, 128) && boundedReportField(form.Id, 128) && boundedReportField(form.Uuid, 256) &&
		boundedOptionalReportField(form.PeerId, 128) && boundedOptionalReportField(form.Info, 16<<10) &&
		boundedOptionalReportField(form.Path, 4096)
}
