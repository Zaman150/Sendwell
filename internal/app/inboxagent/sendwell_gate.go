package inboxagent

import (
	"time"

	"github.com/warmbly/warmbly/internal/app/replyclassify"
)

// taggingWait is how long a draft waits for inbox tagging's verdict.
const taggingWait = 30 * time.Second

// neverDraft refuses a draft on what is known without tagging: an opt-out,
// an auto-reply, an out-of-office or a bounce (classed as an auto-reply) never gets one, whether or not
// tagging has run.
func neverDraft(class, subject, text string) (bool, string) {
	switch class {
	case replyclassify.ClassUnsubscribe:
		return true, "opt-out"
	case replyclassify.ClassAutoReply, replyclassify.ClassOutOfOffice:
		return true, "automatic reply"
	}
	if replyclassify.IsOptOut(subject, text) {
		return true, "opt-out"
	}
	return false, ""
}
