package clientreport

import (
	"testing"
	"time"

	"github.com/warmbly/warmbly/internal/models"
)

func TestSharedReportHidesLeadIdentity(t *testing.T) {
	rep := &models.ClientReport{Name: "Q4", Sections: models.ClientReportSections{Replies: true}, ShowReplySnippets: true}
	a := &models.ClientReportAnalytics{Replies: []models.ClientReportReply{{Name: "Jan de Vries", Email: "jan@bakkerij.nl",
		Campaign: "Bakkerijen", Subject: "Re: Idee voor Bakkerij Jansen", Classification: "positive", Snippet: "Klinkt goed"}}}
	now := time.Now()
	v := buildView(rep, models.ClientReportRange("30d"), now.AddDate(0, 0, -30), now, now, a)
	r := v.Replies[0]
	if r.Name != "" || r.Email != "" || r.Subject != "" {
		t.Fatalf("lead identity in a shared report: %+v", r)
	}
	if r.Campaign != "Bakkerijen" || r.Classification != "positive" || r.Snippet != "Klinkt goed" {
		t.Fatalf("report lost what it may show: %+v", r)
	}
}
