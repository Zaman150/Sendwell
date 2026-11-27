package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/warmbly/warmbly/internal/api/middleware"
	"github.com/warmbly/warmbly/internal/app/inboxtriage"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
)

// triageMaxThreads bounds one insights request.
const triageMaxThreads = 200

// GetTriageCategories lists the Board columns and Triage decisions.
func (h *Handler) GetTriageCategories(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"categories": inboxtriage.Categories})
}

// GetTriageInsights returns intent chips for up to 200 threads.
func (h *Handler) GetTriageInsights(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if orgID == nil || h.Triage == nil {
		errx.Handle(c, errx.New(errx.BadRequest, "no organization selected"))
		return
	}
	var req struct {
		ThreadIDs []string `json:"thread_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.ThreadIDs) > triageMaxThreads {
		errx.Handle(c, errx.New(errx.BadRequest, "thread_ids must list at most 200 threads"))
		return
	}
	chips, xerr := h.Triage.Insights(c.Request.Context(), *orgID, req.ThreadIDs)
	if xerr != nil {
		errx.Handle(c, xerr)
		return
	}
	c.JSON(http.StatusOK, gin.H{"insights": chips})
}

// SetThreadCategory files a thread under a category and corrects the tagger's verdict.
func (h *Handler) SetThreadCategory(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	userID, err := middleware.GetUserUUID(c)
	if orgID == nil || h.Triage == nil || err != nil {
		errx.Handle(c, errx.New(errx.BadRequest, "no organization selected"))
		return
	}
	var req struct {
		ThreadID string `json:"thread_id"`
		Category string `json:"category"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.ThreadID) == "" {
		errx.Handle(c, errx.New(errx.BadRequest, "thread_id and category are required"))
		return
	}
	labels, xerr := h.Triage.Correct(c.Request.Context(), *orgID, userID, req.ThreadID, req.Category)
	if xerr != nil {
		errx.Handle(c, xerr)
		return
	}
	h.auditOrg(c, models.AuditActionUpdate, models.AuditEntityUnibox, nil, nil, map[string]string{"thread_id": req.ThreadID, "category": req.Category})
	c.JSON(http.StatusOK, gin.H{"labels": labels})
}

// ToggleThreadStar stars or unstars a thread.
func (h *Handler) ToggleThreadStar(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	userID, err := middleware.GetUserUUID(c)
	if orgID == nil || h.Triage == nil || err != nil {
		errx.Handle(c, errx.New(errx.BadRequest, "no organization selected"))
		return
	}
	var req struct {
		ThreadID string `json:"thread_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.ThreadID) == "" {
		errx.Handle(c, errx.New(errx.BadRequest, "thread_id is required"))
		return
	}
	labels, starred, xerr := h.Triage.ToggleStar(c.Request.Context(), *orgID, userID, req.ThreadID)
	if xerr != nil {
		errx.Handle(c, xerr)
		return
	}
	h.auditOrg(c, models.AuditActionUpdate, models.AuditEntityUnibox, nil, nil, map[string]string{"thread_id": req.ThreadID, "starred": strconv.FormatBool(starred)})
	c.JSON(http.StatusOK, gin.H{"labels": labels, "starred": starred})
}
