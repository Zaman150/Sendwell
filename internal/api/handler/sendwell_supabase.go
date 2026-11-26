package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
)

// supabaseSourcesResponse lists a workspace's sources and whether the instance can reach Supabase at all.
type supabaseSourcesResponse struct {
	Configured bool                        `json:"configured"`
	Data       []models.SupabaseLeadSource `json:"data"`
}

func (h *Handler) supabaseReady(c *gin.Context) bool {
	if h.SupabaseSync == nil {
		errx.JSON(c, errx.New(errx.ServiceUnavailable, "Supabase lead sync is not available on this instance"))
		return false
	}
	return true
}

func (h *Handler) supabaseSourceID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		errx.JSON(c, errx.New(errx.BadRequest, "invalid id"))
		return uuid.Nil, false
	}
	return id, true
}

// ListSupabaseLeadSources is GET /lead-sync/supabase/sources.
func (h *Handler) ListSupabaseLeadSources(c *gin.Context) {
	orgID, _, ok := h.requireLeadSyncActor(c)
	if !ok || !h.supabaseReady(c) {
		return
	}
	out, xerr := h.SupabaseSync.List(c.Request.Context(), orgID)
	if xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	c.JSON(http.StatusOK, supabaseSourcesResponse{Configured: h.SupabaseSync.Configured(), Data: out})
}

// CreateSupabaseLeadSource is POST /lead-sync/supabase/sources.
func (h *Handler) CreateSupabaseLeadSource(c *gin.Context) {
	orgID, userID, ok := h.requireLeadSyncActor(c)
	if !ok || !h.supabaseReady(c) {
		return
	}
	var in models.SupabaseLeadSourceInput
	if err := c.ShouldBindJSON(&in); err != nil {
		errx.JSON(c, errx.New(errx.BadRequest, "invalid request body"))
		return
	}
	src, xerr := h.SupabaseSync.Create(c.Request.Context(), orgID, userID, &in)
	if xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	h.auditOrg(c, models.AuditActionCreate, models.AuditEntityLeadSyncSource, &src.ID, nil, map[string]string{"provider": "supabase"})
	c.JSON(http.StatusCreated, src)
}

// UpdateSupabaseLeadSource is PATCH /lead-sync/supabase/sources/:id.
func (h *Handler) UpdateSupabaseLeadSource(c *gin.Context) {
	orgID, _, ok := h.requireLeadSyncActor(c)
	if !ok || !h.supabaseReady(c) {
		return
	}
	id, ok := h.supabaseSourceID(c)
	if !ok {
		return
	}
	var in models.SupabaseLeadSourceInput
	if err := c.ShouldBindJSON(&in); err != nil {
		errx.JSON(c, errx.New(errx.BadRequest, "invalid request body"))
		return
	}
	src, xerr := h.SupabaseSync.Update(c.Request.Context(), orgID, id, &in)
	if xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	h.auditOrg(c, models.AuditActionUpdate, models.AuditEntityLeadSyncSource, &id, nil, map[string]string{"provider": "supabase"})
	c.JSON(http.StatusOK, src)
}

// DeleteSupabaseLeadSource is DELETE /lead-sync/supabase/sources/:id.
func (h *Handler) DeleteSupabaseLeadSource(c *gin.Context) {
	orgID, _, ok := h.requireLeadSyncActor(c)
	if !ok || !h.supabaseReady(c) {
		return
	}
	id, ok := h.supabaseSourceID(c)
	if !ok {
		return
	}
	if xerr := h.SupabaseSync.Delete(c.Request.Context(), orgID, id); xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	h.auditOrg(c, models.AuditActionDelete, models.AuditEntityLeadSyncSource, &id, nil, map[string]string{"provider": "supabase"})
	c.Status(http.StatusNoContent)
}

// SyncSupabaseLeadSource is POST /lead-sync/supabase/sources/:id/sync, the dashboard button and the n8n trigger.
// A retry is safe: rows already imported match an existing contact and are skipped.
func (h *Handler) SyncSupabaseLeadSource(c *gin.Context) {
	orgID, _, ok := h.requireLeadSyncActor(c)
	if !ok || !h.supabaseReady(c) {
		return
	}
	id, ok := h.supabaseSourceID(c)
	if !ok {
		return
	}
	result, xerr := h.SupabaseSync.SyncNow(c.Request.Context(), orgID, id)
	if xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	h.auditOrg(c, models.AuditActionImport, models.AuditEntityLeadSyncSource, &id, nil, map[string]string{"trigger": "supabase_sync"})
	c.JSON(http.StatusOK, result)
}
