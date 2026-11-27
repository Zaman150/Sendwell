package leadfinder

import "github.com/warmbly/warmbly/internal/pkg/techdetect"

// homeHTMLMax bounds the home page markup kept for technology detection.
const homeHTMLMax = 512 << 10

// detectTech names the technologies a home page's markup shows.
func detectTech(html string) []string {
	return techdetect.Detect(html, 25)
}
