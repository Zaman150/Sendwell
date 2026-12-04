package leadfinder

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/warmbly/warmbly/internal/models"
	"github.com/warmbly/warmbly/internal/pkg/generation"
)

// What search results about a company say about it and the people at it, for
// the columns its own website leaves empty. Decision makers come the way
// CrossLinked (GPL-3.0, technique only) finds them: public LinkedIn profile
// results for the company, read from their titles, with no LinkedIn login.

// firmoSearch marks a fact read from search results.
const firmoSearch = "web_search"

var (
	// "Jan de Vries - Eigenaar - Kasteel Oudaen | LinkedIn"
	linkedinTitle      = regexp.MustCompile(`^(.+?)\s+[-–—]\s+(.+?)(?:\s+[-–—]\s+(.+?))?$`)
	linkedinTail       = regexp.MustCompile(`(?i)\s*[|·-]\s*linkedin.*$`)
	searchedPersonName = regexp.MustCompile(`^\p{Lu}[\p{L}'’.-]+(?:\s+(?:van|de|der|den|het|ter|ten|von|da|di|le|la|du|del|dos|el)){0,3}(?:\s+\p{Lu}[\p{L}'’.-]+){1,3}$`)
	// "eigenaar Jan de Vries", "owner: Sarah Jones", "opgericht door Piet Bakker"
	roleThenName = regexp.MustCompile(`(?i)\b(eigenaar|eigenaresse|mede-?eigenaar|oprichter|owner|co-?owner|founder|co-?founder|directeur|managing director|ceo|bedrijfsleider|chef-kok|head chef|manager|opgericht door|founded by|run by|gerund door)\b\s*[:,-]?\s*(?:is\s+)?(\p{Lu}[\p{L}'’-]+(?:\s+(?:van|de|der|den|het|ter|ten|von))?(?:\s+\p{Lu}[\p{L}'’-]+){1,2})`)
	// LinkedIn company results: "Company size: 11-50 employees", "11-50 employees", "201-500 medewerkers"
	sizeRange = regexp.MustCompile(`(?i)(\d[\d.,]*)\s*[-–]\s*(\d[\d.,]*)\s+(?:employees|werknemers|medewerkers|mitarbeiter|empleados|salariés)`)
	sizeOpen  = regexp.MustCompile(`(?i)(\d[\d.,]*)\s*\+\s+(?:employees|werknemers|medewerkers|mitarbeiter)`)
	// Registers and directories name the legal form: "Rechtsvorm: Besloten Vennootschap".
	legalFormText = regexp.MustCompile(`(?i)\b(besloten vennootschap|naamloze vennootschap|eenmanszaak|vennootschap onder firma|commanditaire vennootschap|maatschap|stichting|vereniging|coöperatie|cooperatie|gmbh|private limited company|public limited company|sole trader|sole proprietorship|partnership|nonprofit|non-profit)\b`)
)

// foundNameOK keeps a person name that reads like one: two to five words, no digits.
func foundNameOK(s string) bool {
	s = strings.TrimSpace(s)
	if len([]rune(s)) < 5 || len([]rune(s)) > 60 || strings.ContainsAny(s, "0123456789@") {
		return false
	}
	return searchedPersonName.MatchString(s)
}

// peopleFromResults reads decision makers from search results about a
// company: LinkedIn profile titles that name the company, and snippets that
// put a role next to a name.
func peopleFromResults(results []generation.SearchResult, l *models.Lead) []FoundPerson {
	key := strings.Join(nameTokens(l.Name), " ")
	if key == "" {
		return nil
	}
	var out []FoundPerson
	seen := map[string]bool{}
	add := func(name, title, link string) {
		name = strings.TrimSpace(name)
		if !foundNameOK(name) || seen[strings.ToLower(name)] {
			return
		}
		seen[strings.ToLower(name)] = true
		first, last, _ := strings.Cut(name, " ")
		out = append(out, FoundPerson{Name: name, First: first, Last: last, Title: strings.TrimSpace(title), LinkedIn: link,
			Seniority: seniorityOf(title), Source: models.LeadPersonLinkedIn, URL: link})
	}
	for _, r := range results {
		text := folded(r.Title + " " + r.Snippet)
		if !strings.Contains(text, key) {
			continue
		}
		u, _ := url.Parse(r.URL)
		if u != nil && strings.HasSuffix(strings.ToLower(u.Hostname()), "linkedin.com") && strings.HasPrefix(u.Path, "/in/") {
			if m := linkedinTitle.FindStringSubmatch(strings.TrimSpace(linkedinTail.ReplaceAllString(r.Title, ""))); m != nil {
				title := m[2]
				// "Name - Company | LinkedIn" has no title; the middle part is the company.
				if m[3] == "" && strings.Contains(folded(m[2]), key) {
					title = ""
				}
				add(m[1], title, r.URL)
			}
			continue
		}
		for _, m := range roleThenName.FindAllStringSubmatch(r.Title+" "+r.Snippet, 3) {
			add(m[2], roleLabel(m[1]), "")
		}
		if len(out) >= 10 {
			break
		}
	}
	return out
}

// roleLabel turns a matched role phrase into a title.
func roleLabel(role string) string {
	switch r := strings.ToLower(role); {
	case strings.Contains(r, "opgericht door"), strings.Contains(r, "founded by"):
		return "Founder"
	case strings.Contains(r, "run by"), strings.Contains(r, "gerund door"):
		return "Owner"
	default:
		return strings.ToUpper(role[:1]) + role[1:]
	}
}

// factsFromResults reads a company's size, founding year and legal form from
// search results that name it.
func factsFromResults(results []generation.SearchResult, l *models.Lead) models.LeadFirmographics {
	var f models.LeadFirmographics
	key := strings.Join(nameTokens(l.Name), " ")
	if key == "" {
		return f
	}
	year := time.Now().Year()
	for _, r := range results {
		text := r.Title + " " + r.Snippet
		if !strings.Contains(folded(text), key) {
			continue
		}
		if f.EmployeesSource == "" {
			if m := sizeRange.FindStringSubmatch(text); m != nil {
				lo, hi := parseCount(m[1]), parseCount(m[2])
				if lo > 0 && hi >= lo {
					f.EmployeesMin, f.EmployeesMax, f.EmployeesSource = lo, hi, firmoSearch
				}
			} else if m := sizeOpen.FindStringSubmatch(text); m != nil {
				if n := parseCount(m[1]); n > 0 {
					f.EmployeesMin, f.EmployeesSource = n, firmoSearch
				}
			} else if sf := siteFirmographics("", []ReadPage{{Text: text}}, 0, year); sf.EmployeesSource == firmoWebsite {
				f.EmployeesMin, f.EmployeesMax, f.EmployeesSource = sf.EmployeesMin, sf.EmployeesMax, firmoSearch
			}
		}
		if f.Founded == 0 {
			if m := foundedText.FindStringSubmatch(text); m != nil {
				if y, _ := strconv.Atoi(m[1]); y > 1600 && y <= year {
					f.Founded, f.FoundedSource = y, firmoSearch
				}
			}
		}
		if f.CompanyType == "" {
			if m := legalFormText.FindStringSubmatch(text); m != nil {
				t := kvkCompanyType(m[1])
				switch strings.ToLower(m[1]) {
				case "gmbh", "private limited company":
					t = models.CompanyTypePrivate
				case "public limited company":
					t = models.CompanyTypePublic
				case "sole trader", "sole proprietorship":
					t = models.CompanyTypeSelfEmployed
				case "partnership":
					t = models.CompanyTypePartnership
				case "nonprofit", "non-profit":
					t = models.CompanyTypeNonprofit
				}
				if t != "" {
					f.CompanyType, f.CompanyTypeSource = t, firmoSearch
				}
			}
		}
	}
	return f
}

// factsMissing reports whether a search could add company facts or people.
func factsMissing(f *models.LeadFirmographics) bool {
	return f == nil || f.EmployeesSource == "" || f.EmployeesSource == firmoTeamPage || f.Founded == 0 || f.CompanyType == ""
}

// factWords ask for size and founding in the words the company's country writes them in.
func factWords(country string) string {
	switch strings.ToUpper(country) {
	case "NL", "BE":
		return "medewerkers OR opgericht OR kvk OR employees"
	case "DE", "AT", "CH":
		return "Mitarbeiter OR gegründet OR employees"
	}
	return "employees OR founded"
}

// companyQueries are the searches about a company and its people: its
// LinkedIn page and staff, and registers that name its legal form.
func companyQueries(l *models.Lead) (facts, people string) {
	name := `"` + strings.TrimSpace(l.Name) + `"`
	where := strings.TrimSpace(l.City)
	facts = strings.TrimSpace(name + " " + where + " " + factWords(l.Country))
	people = "site:linkedin.com/in " + name
	return facts, people
}

// searchCompany fills company facts the site left out from search results and,
// when people are wanted and the site named too few, adds people from public
// LinkedIn results. search runs one query with an idempotency suffix.
func (s *Service) searchCompany(ctx context.Context, l *models.Lead, wantPeople bool, search func(query, key string) []generation.SearchResult, people *[]FoundPerson) {
	factsQ, peopleQ := companyQueries(l)
	needFacts, needPeople := factsMissing(l.Site.Firmographics), wantPeople && people != nil
	var queries, keys []string
	if needFacts {
		queries, keys = append(queries, factsQ), append(keys, ":facts")
	}
	if needPeople {
		queries, keys = append(queries, peopleQ), append(keys, ":people")
	}
	results := searchEach(search, queries, keys)
	if needFacts {
		hits := results[0]
		if f := factsFromResults(hits, l); f.EmployeesSource != "" || f.Founded != 0 || f.CompanyType != "" {
			if l.Site.Firmographics == nil {
				l.Site.Firmographics = &models.LeadFirmographics{}
			}
			cur := l.Site.Firmographics
			if cur.EmployeesSource == firmoTeamPage && f.EmployeesSource != "" {
				cur.EmployeesSource = ""
			}
			mergeFirmographics(cur, f)
			if cur.RevenueSource == firmoEstimate {
				cur.RevenueMin, cur.RevenueMax, cur.RevenueSource = 0, 0, ""
			}
			estimateRevenue(cur)
			s.matchICP(ctx, l)
		}
		if wantPeople && people != nil {
			*people = append(*people, peopleFromResults(hits, l)...)
		}
	}
	if needPeople {
		*people = append(*people, peopleFromResults(results[len(results)-1], l)...)
	}
}
