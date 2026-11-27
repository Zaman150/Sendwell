package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/warmbly/warmbly/internal/api/middleware"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/repository"
)

func (h *Handler) outboxState(c *gin.Context) (gin.H, bool) {
	orgID := middleware.GetOrganizationID(c)
	if orgID == nil || h.Outbox == nil {
		errx.Handle(c, errx.New(errx.BadRequest, "no organization selected"))
		return nil, false
	}
	ctx := c.Request.Context()
	controls, err := h.Outbox.Controls(ctx, *orgID)
	if err != nil {
		errx.Handle(c, errx.InternalError())
		return nil, false
	}
	queue, err := h.Outbox.Queue(ctx, *orgID)
	if err != nil {
		errx.Handle(c, errx.InternalError())
		return nil, false
	}
	if queue == nil {
		queue = []repository.OutboxQueue{}
	}
	drafts, err := h.Outbox.PendingReplyDrafts(ctx, *orgID)
	if err != nil {
		errx.Handle(c, errx.InternalError())
		return nil, false
	}
	return gin.H{"controls": controls, "campaigns": queue, "reply_drafts": drafts}, true
}

// GetOutbox returns the Approval Outbox: campaigns with leads waiting, AI reply
// drafts waiting, and the approval and pause switches.
func (h *Handler) GetOutbox(c *gin.Context) {
	if state, ok := h.outboxState(c); ok {
		c.JSON(http.StatusOK, state)
	}
}

// UpdateOutbox sets whether new campaigns start in approval mode, and pauses
// or resumes all campaign sending for the workspace.
func (h *Handler) UpdateOutbox(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if orgID == nil || h.Outbox == nil {
		errx.Handle(c, errx.New(errx.BadRequest, "no organization selected"))
		return
	}
	var in struct {
		ApprovalDefault *bool   `json:"approval_default"`
		Paused          *bool   `json:"paused"`
		PausedReason    *string `json:"paused_reason"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		errx.Handle(c, errx.New(errx.BadRequest, "invalid request body"))
		return
	}
	ctx := c.Request.Context()
	userID, _ := middleware.GetUserUUID(c)
	if in.ApprovalDefault != nil {
		if err := h.Outbox.SetApprovalDefault(ctx, *orgID, *in.ApprovalDefault); err != nil {
			errx.Handle(c, errx.InternalError())
			return
		}
	}
	if in.Paused != nil {
		reason := ""
		if in.PausedReason != nil {
			reason = strings.TrimSpace(*in.PausedReason)
			if r := []rune(reason); len(r) > 200 {
				reason = string(r[:200])
			}
		}
		if err := h.Outbox.SetWorkspacePause(ctx, *orgID, userID, *in.Paused, reason); err != nil {
			errx.Handle(c, errx.InternalError())
			return
		}
	}
	h.auditOrg(c, models.AuditActionUpdate, models.AuditEntityOrganization, orgID, nil, map[string]string{"section": "outbox"})
	if state, ok := h.outboxState(c); ok {
		c.JSON(http.StatusOK, state)
	}
}

// AdminGetSendingPause reads the instance-wide pause.
func (h *Handler) AdminGetSendingPause(c *gin.Context) {
	if h.Outbox == nil {
		errx.Handle(c, errx.New(errx.ServiceUnavailable, "the outbox is not available"))
		return
	}
	at, reason, err := h.Outbox.InstancePause(c.Request.Context())
	if err != nil {
		errx.Handle(c, errx.InternalError())
		return
	}
	c.JSON(http.StatusOK, gin.H{"paused": at != nil, "paused_at": at, "paused_reason": reason})
}

// AdminSetSendingPause pauses or resumes campaign sending on the whole instance.
func (h *Handler) AdminSetSendingPause(c *gin.Context) {
	if h.Outbox == nil {
		errx.Handle(c, errx.New(errx.ServiceUnavailable, "the outbox is not available"))
		return
	}
	var in struct {
		Paused bool   `json:"paused"`
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		errx.Handle(c, errx.New(errx.BadRequest, "invalid request body"))
		return
	}
	userID, _ := middleware.GetUserUUID(c)
	if err := h.Outbox.SetInstancePause(c.Request.Context(), userID, in.Paused, strings.TrimSpace(in.Reason)); err != nil {
		errx.Handle(c, errx.InternalError())
		return
	}
	h.AdminGetSendingPause(c)
}
