package handler

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/warmbly/warmbly/internal/api/middleware"
	"github.com/warmbly/warmbly/internal/app/ghl"
	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
)

// GHLHandler serves the HighLevel sync settings and its public workflow webhook.
type GHLHandler struct {
	*Handler
	GHL *ghl.Service
}

// NewGHLHandler wraps h with the HighLevel service; svc may be nil where the sync is not wired.
func NewGHLHandler(h *Handler, svc *ghl.Service) *GHLHandler {
	return &GHLHandler{Handler: h, GHL: svc}
}

func (h *GHLHandler) ready(c *gin.Context) bool {
	if h.GHL == nil {
		errx.JSON(c, errx.New(errx.ServiceUnavailable, "HighLevel sync is not available on this instance"))
		return false
	}
	return true
}

// GetGHLSettings is GET /integrations/gohighlevel/settings.
func (h *GHLHandler) GetGHLSettings(c *gin.Context) {
	orgID, ok := requireOrgID(c)
	if !ok || !h.ready(c) {
		return
	}
	out, xerr := h.GHL.Settings(c.Request.Context(), orgID)
	if xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	c.JSON(http.StatusOK, out)
}

// UpdateGHLSettings is PUT /integrations/gohighlevel/settings. Saving the same body twice leaves the same state.
func (h *GHLHandler) UpdateGHLSettings(c *gin.Context) {
	orgID, ok := requireOrgID(c)
	if !ok || !h.ready(c) {
		return
	}
	userID, err := uuid.Parse(middleware.GetUserID(c))
	if err != nil {
		errx.JSON(c, errx.New(errx.Unauthorized, "invalid user"))
		return
	}
	var in models.GHLSettingsInput
	if err := c.ShouldBindJSON(&in); err != nil {
		errx.JSON(c, errx.InvalidBody(err))
		return
	}
	out, xerr := h.GHL.Update(c.Request.Context(), orgID, userID, &in)
	if xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	meta := map[string]string{"provider": string(models.IntegrationGoHighLevel), "enabled": strconv.FormatBool(out.Enabled)}
	if in.RotateInboundSecret {
		meta["rotated_inbound_secret"] = "true"
	}
	h.auditOrg(c, models.AuditActionUpdate, models.AuditEntityIntegration, nil, nil, meta)
	c.JSON(http.StatusOK, out)
}

// TestGHLConnection is POST /integrations/gohighlevel/test: lists pipelines with the given or stored credentials.
func (h *GHLHandler) TestGHLConnection(c *gin.Context) {
	orgID, ok := requireOrgID(c)
	if !ok || !h.ready(c) {
		return
	}
	var in models.GHLTestInput
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&in); err != nil {
			errx.JSON(c, errx.InvalidBody(err))
			return
		}
	}
	out, xerr := h.GHL.Test(c.Request.Context(), orgID, &in)
	if xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "pipelines": out})
}

// ListGHLPipelines is GET /integrations/gohighlevel/pipelines.
func (h *GHLHandler) ListGHLPipelines(c *gin.Context) {
	orgID, ok := requireOrgID(c)
	if !ok || !h.ready(c) {
		return
	}
	out, xerr := h.GHL.Pipelines(c.Request.Context(), orgID)
	if xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

// ListGHLPushes is GET /integrations/gohighlevel/pushes: the most recent interested replies sent to HighLevel.
func (h *GHLHandler) ListGHLPushes(c *gin.Context) {
	orgID, ok := requireOrgID(c)
	if !ok || !h.ready(c) {
		return
	}
	limit := 50
	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			errx.JSON(c, errx.New(errx.BadRequest, "limit must be between 1 and 200"))
			return
		}
		limit = n
	}
	out, xerr := h.GHL.Pushes(c.Request.Context(), orgID, limit)
	if xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}

// ghlInboundSecret reads the secret from X-Sendwell-Secret, else a Bearer token.
func ghlInboundSecret(c *gin.Context) string {
	if v := strings.TrimSpace(c.GetHeader("X-Sendwell-Secret")); v != "" {
		return v
	}
	if v, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// InboundGHLWebhook is POST /api/v1/integrations/inbound/gohighlevel/:hookId, called by a HighLevel workflow.
// A retry is safe: the contact is upserted by email and an enrolment that exists is kept.
func (h *GHLHandler) InboundGHLWebhook(c *gin.Context) {
	if !h.ready(c) {
		return
	}
	hookID, err := uuid.Parse(c.Param("hookId"))
	if err != nil {
		errx.JSON(c, ghl.ErrInboundUnauthorized)
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, ghl.MaxInboundBody+1))
	if err != nil {
		errx.JSON(c, errx.New(errx.BadRequest, "could not read the body"))
		return
	}
	if len(body) > ghl.MaxInboundBody {
		errx.JSON(c, errx.New(errx.BadRequest, "the body is larger than 64 KB"))
		return
	}
	payload, err := ghl.ParseInbound(body)
	if err != nil {
		errx.JSON(c, errx.New(errx.BadRequest, "the body is not a JSON object"))
		return
	}
	out, xerr := h.GHL.Inbound(c.Request.Context(), hookID, ghlInboundSecret(c), payload)
	if xerr != nil {
		errx.JSON(c, xerr)
		return
	}
	if out.ContactID != nil {
		log.Info().Str("hook_id", hookID.String()).Str("contact_id", out.ContactID.String()).Msg("ghl: inbound enrolled")
	}
	c.JSON(http.StatusOK, out)
}
