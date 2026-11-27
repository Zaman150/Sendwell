package leadfinder

import (
	"sort"
	"sync"

	wappalyzer "github.com/projectdiscovery/wappalyzergo"
	"github.com/rs/zerolog/log"
)

// homeHTMLMax bounds the home page markup kept for technology detection.
const homeHTMLMax = 512 << 10

var (
	techOnce     sync.Once
	techDetector *wappalyzer.Wappalyze
)

// detectTech names the technologies a home page's markup shows.
func detectTech(html string) []string {
	if html == "" {
		return nil
	}
	techOnce.Do(func() {
		d, err := wappalyzer.New()
		if err != nil {
			log.Warn().Err(err).Msg("lead finder: technology detection unavailable")
			return
		}
		techDetector = d
	})
	if techDetector == nil {
		return nil
	}
	found := techDetector.Fingerprint(map[string][]string{}, []byte(html))
	out := make([]string, 0, len(found))
	for name := range found {
		out = append(out, name)
	}
	sort.Strings(out)
	if len(out) > 25 {
		out = out[:25]
	}
	return out
}
