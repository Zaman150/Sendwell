package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/warmbly/warmbly/internal/errx"
	"github.com/warmbly/warmbly/internal/models"
)

// AdminWarmupPoolGate is each pool's verdict under the minimum, with who is in it (Sendwell).
func (h *Handler) AdminWarmupPoolGate(c *gin.Context) {
	if h.PoolGate == nil {
		errx.JSON(c, errx.New(errx.ServiceUnavailable, "The warmup pool gate is not available on this instance."))
		return
	}
	ctx := c.Request.Context()
	out := []gin.H{}
	for _, pool := range []models.WarmupPoolType{models.WarmupPoolPremium, models.WarmupPoolFree} {
		breakdown, err := h.PoolGate.Breakdown(ctx, string(pool))
		if err != nil {
			errx.JSON(c, errx.InternalError())
			return
		}
		out = append(out, gin.H{"readiness": h.PoolGate.Readiness(ctx, string(pool)), "breakdown": breakdown})
	}
	c.JSON(http.StatusOK, gin.H{"data": out})
}
