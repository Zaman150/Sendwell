package handler

import (
	"bytes"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/warmbly/warmbly/internal/api/middleware"
	"github.com/warmbly/warmbly/internal/app/compliance"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
)

// auditMaxEvents bounds one contact's audit export.
const auditMaxEvents = 5000

// GetCompliance returns the workspace's sender identity and whether campaigns may launch.
func (h *Handler) GetCompliance(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if orgID == nil || h.Compliance == nil {
		errx.Handle(c, errx.New(errx.BadRequest, "no organization selected"))
		return
	}
	s, xerr := h.Compliance.Get(c.Request.Context(), *orgID)
	if xerr != nil {
		errx.Handle(c, xerr)
		return
	}
	c.JSON(http.StatusOK, gin.H{"settings": s, "complete": compliance.Complete(s), "identity_line": compliance.IdentityLine(s),
		"source_line_example": compliance.SourceLine(s, "https://www.example.nl/contact")})
}

// UpdateCompliance saves the workspace's sender identity.
func (h *Handler) UpdateCompliance(c *gin.Context) {
	orgID := middleware.GetOrganizationID(c)
	if orgID == nil || h.Compliance == nil {
		errx.Handle(c, errx.New(errx.BadRequest, "no organization selected"))
		return
	}
	var in models.ComplianceSettings
	if err := c.ShouldBindJSON(&in); err != nil {
		errx.Handle(c, errx.New(errx.BadRequest, "invalid request body"))
		return
	}
	userID, _ := middleware.GetUserUUID(c)
	s, xerr := h.Compliance.Save(c.Request.Context(), *orgID, userID, in)
	if xerr != nil {
		errx.Handle(c, xerr)
		return
	}
	h.auditOrg(c, models.AuditActionUpdate, models.AuditEntityOrganization, orgID, nil, map[string]string{"section": "compliance"})
	c.JSON(http.StatusOK, gin.H{"settings": s, "complete": true, "identity_line": compliance.IdentityLine(s),
		"source_line_example": compliance.SourceLine(s, "https://www.example.nl/contact")})
}

// ExportContactAudit downloads one contact's audit trail as CSV: what is held,
// where it came from, its verification and every event.
func (h *Handler) ExportContactAudit(c *gin.Context) {
	userID, err := middleware.GetUserUUID(c)
	if err != nil {
		errx.Handle(c, errx.ErrAuth)
		return
	}
	orgID := middleware.GetOrganizationID(c)
	if orgID == nil {
		errx.Handle(c, errx.New(errx.BadRequest, "no organization selected"))
		return
	}
	contactID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		errx.Handle(c, errx.ErrUuid)
		return
	}
	ctx := c.Request.Context()
	detail, xerr := h.ContactService.GetDetail(ctx, userID, orgID, contactID)
	if xerr != nil {
		errx.Handle(c, xerr)
		return
	}
	var events []models.ContactTimelineEvent
	var cursor *models.ContactTimelineKey
	for len(events) < auditMaxEvents {
		page, xerr := h.ContactService.ListTimeline(ctx, *orgID, contactID, 200, cursor)
		if xerr != nil {
			errx.Handle(c, xerr)
			return
		}
		events = append(events, page.Data...)
		if !page.Pagination.HasMore || len(page.Data) == 0 {
			break
		}
		last := page.Data[len(page.Data)-1].Key
		cursor = &last
	}
	var buf bytes.Buffer
	if err := compliance.WriteAuditCSV(&buf, compliance.AuditRows(detail, events, time.Now())); err != nil {
		errx.Handle(c, errx.InternalError())
		return
	}
	h.auditOrg(c, models.AuditActionExport, models.AuditEntityContact, &contactID, nil, map[string]string{"what": "audit_trail"})
	name := strings.NewReplacer("@", "_at_", "/", "_", "\"", "").Replace(detail.Email)
	c.Header("Content-Disposition", `attachment; filename="audit-`+name+`.csv"`)
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
}
