package handler

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/warmbly/warmbly/internal/app/leadfinder"
)

// relayAuthorized checks the verify relay's own token; without one the routes do not exist.
func relayAuthorized(c *gin.Context) bool {
	want := strings.TrimSpace(os.Getenv("VERIFY_RELAY_TOKEN"))
	got := strings.TrimSpace(strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer "))
	if want == "" || len(want) < 32 {
		c.Status(http.StatusNotFound)
		return false
	}
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		c.Status(http.StatusUnauthorized)
		return false
	}
	return true
}

// RelayPendingEmails hands a verify relay the addresses waiting for a mailbox check.
func (h *Handler) RelayPendingEmails(c *gin.Context) {
	if !relayAuthorized(c) {
		return
	}
	if h.LeadFinderService == nil {
		c.Status(http.StatusNotFound)
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	list, err := h.LeadFinderService.RelayPending(c.Request.Context(), limit, c.Query("recheck") == "1")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not list pending addresses"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": list})
}

// RelayVerdicts records what a verify relay found.
func (h *Handler) RelayVerdicts(c *gin.Context) {
	if !relayAuthorized(c) {
		return
	}
	if h.LeadFinderService == nil {
		c.Status(http.StatusNotFound)
		return
	}
	var body struct {
		Data []leadfinder.RelayVerdict `json:"data"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || len(body.Data) > 500 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "send up to 500 verdicts as {\"data\": [...]}"})
		return
	}
	n, err := h.LeadFinderService.ApplyRelayVerdicts(c.Request.Context(), body.Data)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not record verdicts", "applied": n})
		return
	}
	c.JSON(http.StatusOK, gin.H{"applied": n})
}
