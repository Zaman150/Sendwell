package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/api/middleware"
	"github.com/warmbly/warmbly/internal/app/supabasesync"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/buyingsignals"
)

// GetICP returns the workspace's ideal customer profile and the signal catalog.
func (h *Handler) GetICP(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if orgID == nil || h.ICP == nil {
		errx.Handle(c, errx.New(errx.BadRequest, "no organization selected"))
		return
	}
	p, xerr := h.ICP.Get(c.Request.Context(), *orgID)
	if xerr != nil {
		errx.Handle(c, xerr)
		return
	}
	c.JSON(http.StatusOK, gin.H{"profile": p, "signals": buyingsignals.Catalog, "ai_ready": h.ICP.AI != nil})
}

// UpdateICP saves the workspace's ideal customer profile.
func (h *Handler) UpdateICP(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if orgID == nil || h.ICP == nil {
		errx.Handle(c, errx.New(errx.BadRequest, "no organization selected"))
		return
	}
	var in models.ICPProfile
	if err := c.ShouldBindJSON(&in); err != nil {
		errx.Handle(c, errx.New(errx.BadRequest, "invalid request body"))
		return
	}
	userID, _ := middleware.GetUserUUID(c)
	p, xerr := h.ICP.Save(c.Request.Context(), *orgID, userID, in)
	if xerr != nil {
		errx.Handle(c, xerr)
		return
	}
	h.auditOrg(c, models.AuditActionUpdate, models.AuditEntityOrganization, orgID, nil, map[string]string{"section": "icp"})
	c.JSON(http.StatusOK, gin.H{"profile": p, "signals": buyingsignals.Catalog, "ai_ready": h.ICP.AI != nil})
}

// LearnICP drafts a profile from a website. Nothing is saved.
func (h *Handler) LearnICP(c *gin.Context) {
	if middleware.GetOrganizationID(c) == nil || h.ICP == nil {
		errx.Handle(c, errx.New(errx.BadRequest, "no organization selected"))
		return
	}
	var in struct {
		WebsiteURL string `json:"website_url"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		errx.Handle(c, errx.New(errx.BadRequest, "invalid request body"))
		return
	}
	d, xerr := h.ICP.Learn(c.Request.Context(), in.WebsiteURL)
	if xerr != nil {
		errx.Handle(c, xerr)
		return
	}
	c.JSON(http.StatusOK, d)
}

// PushLeadsToSupabase upserts the selected leads and their people into a
// Supabase table, in the shape the Supabase lead sync reads. Guessed and
// invalid addresses are not pushed.
func (h *Handler) PushLeadsToSupabase(c *gin.Context) {
	orgID, _, ok := h.leadsReady(c)
	if !ok {
		return
	}
	var req struct {
		models.LeadSelection
		TableName string `json:"table_name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		errx.JSON(c, errx.InvalidBody(err))
		return
	}
	cfg := supabasesync.ConfigFromEnv()
	if !cfg.Configured() {
		errx.Handle(c, errx.NewWithIdentifier(errx.Unprocessable, "supabase_not_configured", "Supabase is not set up on this instance. Set SUPABASE_URL and SUPABASE_SERVICE_ROLE_KEY on the backend."))
		return
	}
	rows, skipped, err := h.LeadFinderService.PushRows(c.Request.Context(), orgID, &req.LeadSelection)
	if err != nil {
		leadsFail(c, err, "supabase push")
		return
	}
	out := make([]supabasesync.Row, 0, len(rows))
	for _, r := range rows {
		out = append(out, supabasesync.Row(r))
	}
	pushed, err := supabasesync.Push(c.Request.Context(), cfg, strings.TrimSpace(req.TableName), out)
	if err != nil {
		errx.Handle(c, errx.NewWithIdentifier(errx.BadRequest, "supabase_push_failed", "Supabase did not take the rows: check the table name and that it has an email column with a unique constraint."))
		return
	}
	h.auditOrg(c, models.AuditActionExport, models.AuditEntityContact, nil, nil, map[string]string{"what": "supabase_push", "rows": strconv.Itoa(pushed)})
	c.JSON(http.StatusOK, gin.H{"pushed": pushed, "skipped": skipped})
}

// RunLeadAIColumn answers one AI column for up to 25 leads and returns them.
func (h *Handler) RunLeadAIColumn(c *gin.Context) {
	orgID, _, ok := h.leadsReady(c)
	if !ok {
		return
	}
	var req struct {
		ColumnID string      `json:"column_id"`
		LeadIDs  []uuid.UUID `json:"lead_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		errx.JSON(c, errx.InvalidBody(err))
		return
	}
	leads, err := h.LeadFinderService.RunAIColumn(c.Request.Context(), orgID, req.ColumnID, req.LeadIDs)
	if err != nil {
		leadsFail(c, err, "ai column")
		return
	}
	h.auditOrg(c, models.AuditActionUpdate, models.AuditEntityLead, nil, nil, map[string]string{"ai_column": req.ColumnID, "count": strconv.Itoa(len(leads))})
	c.JSON(http.StatusOK, gin.H{"data": leads})
}

// PlanLeadSearch turns a description of the leads someone wants into a search
// for the dashboard to fill in; nothing runs from it.
func (h *Handler) PlanLeadSearch(c *gin.Context) {
	orgID, _, ok := h.leadsReady(c)
	if !ok {
		return
	}
	var req struct {
		Prompt string `json:"prompt"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		errx.JSON(c, errx.InvalidBody(err))
		return
	}
	plan, err := h.LeadFinderService.PlanSearch(c.Request.Context(), orgID, req.Prompt)
	if err != nil {
		leadsFail(c, err, "search plan")
		return
	}
	c.JSON(http.StatusOK, plan)
}
