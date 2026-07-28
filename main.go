package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

const cacheTTL = 365 * 24 * time.Hour

type xmlDay struct {
	XMLName    xml.Name      `xml:"day"`
	Date       string        `xml:"date,attr"`
	Categories []xmlCategory `xml:"category"`
}
type xmlCategory struct {
	Name  string    `xml:"name,attr"`
	Meals []xmlMeal `xml:"meal"`
}
type xmlMeal struct {
	Name   string     `xml:"name"`
	Notes  []string   `xml:"note,omitempty"`
	Prices []xmlPrice `xml:"price"`
}
type xmlPrice struct {
	Role  string `xml:"role,attr"`
	Value string `xml:",chardata"`
}

const omProlog = `<?xml version="1.0" encoding="UTF-8"?>
<openmensa version="2.1" xmlns="http://openmensa.org/open-mensa-v2" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="http://openmensa.org/open-mensa-v2 http://openmensa.org/open-mensa-v2.xsd">
  <version>1.0</version>`

var weekdays = [7]string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

func buildXML(slug, date string, cats []*Category) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(omProlog)
	b.WriteString("\n  <canteen>\n")
	info := canteenInfoMap[slug]
	fmt.Fprintf(&b, "    <name>%s</name>\n    <address>%s</address>\n    <city>%s</city>\n", xmlEscape(info.Name), xmlEscape(info.Address), xmlEscape(info.City))
	fmt.Fprintf(&b, "    <location latitude=\"%.4f\" longitude=\"%.4f\"/>\n    <availability>public</availability>\n    <times type=\"opening\">\n", info.Latitude, info.Longitude)
	for i, name := range weekdays {
		if info.Hours[i] == "" {
			fmt.Fprintf(&b, "      <%s closed=\"true\"/>\n", name)
		} else {
			fmt.Fprintf(&b, "      <%s open=\"%s\"/>\n", name, info.Hours[i])
		}
	}
	b.WriteString("    </times>\n")
	if len(cats) == 0 {
		fmt.Fprintf(&b, "    <day date=%q><closed/></day>\n", date)
	} else {
		day := xmlDay{Date: date}
		for _, cat := range cats {
			x := xmlCategory{Name: cat.Title}
			for _, meal := range cat.Meals {
				notes := append(append([]string{}, meal.Allergens...), meal.Additives...)
				x.Meals = append(x.Meals, xmlMeal{Name: meal.Title, Notes: notes, Prices: []xmlPrice{{"student", price(meal.StudentPrice)}, {"employee", price(meal.StaffPrice)}, {"other", price(meal.GuestPrice)}}})
			}
			day.Categories = append(day.Categories, x)
		}
		data, err := xml.MarshalIndent(day, "    ", "  ")
		if err != nil {
			return nil, err
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	b.WriteString("  </canteen>\n</openmensa>")
	return b.Bytes(), nil
}
func xmlEscape(s string) string { var b bytes.Buffer; xml.EscapeText(&b, []byte(s)); return b.String() }
func price(cents int) string    { return fmt.Sprintf("%.2f", float64(cents)/100) }

type server struct {
	cache   *cache
	fetchMu sync.Mutex
	baseURL string
}

func (s *server) getOrFetch(canteen, date string) ([]byte, error) {
	key := canteen + ":" + date
	if data, ok := s.cache.get(key); ok {
		return data, nil
	}
	s.fetchMu.Lock()
	defer s.fetchMu.Unlock()
	if data, ok := s.cache.get(key); ok {
		return data, nil
	}
	cats, err := FetchMenu(canteen, date)
	if err != nil {
		return nil, err
	}
	data, err := buildXML(canteen, date, cats)
	if err == nil {
		s.cache.set(key, data, cacheTTL)
	}
	return data, err
}
func (s *server) refresh(canteen, date string) {
	if _, err := s.getOrFetch(canteen, date); err != nil {
		log.Printf("refresh %s/%s: %v", canteen, date, err)
	}
}
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case len(parts) == 1 && parts[0] == "":
		s.handleList(w, r)
	case len(parts) == 2 && parts[0] == "canteens" && parts[1] == "index.json":
		s.handleIndex(w, r)
	case len(parts) == 1:
		s.handleMenu(w, parts[0], time.Now().Format("2006-01-02"))
	case len(parts) == 2:
		s.handleMenu(w, parts[0], parts[1])
	default:
		http.NotFound(w, r)
	}
}

var homeTmpl = template.Must(template.New("home").Funcs(template.FuncMap{
	"price": func(cents int) string {
		if cents == 0 {
			return "–"
		}
		return fmt.Sprintf("%.2f €", float64(cents)/100)
	},
	"notes": func(m *Meal) string {
		return strings.Join(append(append([]string{}, m.Allergens...), m.Additives...), ", ")
	},
}).Parse(`<!DOCTYPE html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>AKAFOE Mensen – {{.Date}}</title>
<style>
*{box-sizing:border-box}
body{font-family:system-ui,sans-serif;margin:0;padding:1rem 2rem;background:#f5f5f5;color:#222}
h1{margin-bottom:.25rem}
p.date{color:#555;margin-top:0}
section{background:#fff;border-radius:6px;padding:1rem 1.25rem;margin-bottom:1.5rem;box-shadow:0 1px 3px rgba(0,0,0,.1)}
h2{margin:.0 0 .75rem;font-size:1.1rem}
table{border-collapse:collapse;width:100%;font-size:.9rem}
th{text-align:left;padding:.35rem .5rem;border-bottom:2px solid #ddd;white-space:nowrap}
td{padding:.3rem .5rem;border-bottom:1px solid #eee;vertical-align:top}
td.price{text-align:right;white-space:nowrap}
.notes{color:#666;font-size:.8rem}
.empty{color:#999;font-style:italic}
</style>
</head>
<body>
<h1>AKAFOE Mensen</h1>
<p class="date">{{.Date}}</p>
{{range .Canteens}}
<section>
  <h2>{{.DisplayName}} <a href="/{{.Slug}}/{{$.Date}}" style="font-size:.8rem;font-weight:normal;color:#888">XML</a></h2>
  {{if .Cats}}
  <table>
    <thead><tr><th>Kategorie</th><th>Gericht</th><th>Hinweise</th><th>Stud.</th><th>Bed.</th><th>Gast</th></tr></thead>
    <tbody>
    {{range .Cats}}{{$cat := .Title}}{{range .Meals}}<tr>
      <td>{{$cat}}</td>
      <td>{{.Title}}</td>
      <td class="notes">{{notes .}}</td>
      <td class="price">{{price .StudentPrice}}</td>
      <td class="price">{{price .StaffPrice}}</td>
      <td class="price">{{price .GuestPrice}}</td>
    </tr>{{end}}{{end}}
    </tbody>
  </table>
  {{else}}<p class="empty">Keine Angebote / geschlossen</p>{{end}}
</section>
{{end}}
</body></html>`))

type canteenPage struct {
	DisplayName string
	Slug        string
	Cats        []*Category
}

type homePage struct {
	Date     string
	Canteens []canteenPage
}

func (s *server) handleList(w http.ResponseWriter, _ *http.Request) {
	today := time.Now().Format("2006-01-02")
	slugs := make([]string, 0, len(canteenInfoMap))
	for slug := range canteenInfoMap {
		slugs = append(slugs, slug)
	}
	sort.Strings(slugs)

	type result struct {
		slug string
		cats []*Category
	}
	results := make([]result, len(slugs))
	var wg sync.WaitGroup
	for i, slug := range slugs {
		wg.Add(1)
		go func(i int, slug string) {
			defer wg.Done()
			cats, err := FetchMenu(slug, today)
			if err != nil {
				log.Printf("homepage fetch %s: %v", slug, err)
			}
			results[i] = result{slug: slug, cats: cats}
		}(i, slug)
	}
	wg.Wait()

	page := homePage{Date: today, Canteens: make([]canteenPage, 0, len(results))}
	for _, result := range results {
		page.Canteens = append(page.Canteens, canteenPage{
			DisplayName: canteenInfoMap[result.slug].Name,
			Slug:        result.slug,
			Cats:        result.cats,
		})
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := homeTmpl.Execute(w, page); err != nil {
		log.Printf("homepage template: %v", err)
	}
}
func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	base := s.baseURL
	if base == "" {
		scheme := "http"
		if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
			scheme = "https"
		}
		base = scheme + "://" + r.Host
	}
	result := map[string]string{}
	for slug := range canteenInfoMap {
		result[slug] = strings.TrimRight(base, "/") + "/" + slug
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(result)
}
func (s *server) handleMenu(w http.ResponseWriter, canteen, date string) {
	if _, ok := canteenInfoMap[canteen]; !ok {
		http.Error(w, "unknown canteen", http.StatusNotFound)
		return
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		http.Error(w, "invalid date format, expected YYYY-MM-DD", http.StatusBadRequest)
		return
	}
	data, err := s.getOrFetch(canteen, date)
	if err != nil {
		log.Printf("fetch %s/%s: %v", canteen, date, err)
		http.Error(w, "upstream error: "+err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Write(data)
}

func parseRefreshTimes(s string) [][2]int {
	var result [][2]int
	for _, part := range strings.Split(s, ",") {
		var h, m int
		if _, err := fmt.Sscanf(strings.TrimSpace(part), "%d:%d", &h, &m); err == nil && h >= 0 && h < 24 && m >= 0 && m < 60 {
			result = append(result, [2]int{h, m})
		}
	}
	return result
}
func (s *server) runScheduler(times [][2]int) {
	for {
		now := time.Now()
		var next time.Time
		for _, tm := range times {
			candidate := time.Date(now.Year(), now.Month(), now.Day(), tm[0], tm[1], 0, 0, now.Location())
			if !candidate.After(now) {
				candidate = candidate.AddDate(0, 0, 1)
			}
			if next.IsZero() || candidate.Before(next) {
				next = candidate
			}
		}
		time.Sleep(time.Until(next))
		today := time.Now().Format("2006-01-02")
		for slug := range canteenInfoMap {
			go s.refresh(slug, today)
		}
	}
}

func main() {
	port := flag.Int("port", 8080, "TCP port")
	listen := flag.String("listen", "127.0.0.1", "listen address")
	base := flag.String("base-url", "", "public base URL")
	cacheDir := flag.String("cache-dir", "", "directory for persistent cached menu responses; disabled when empty")
	refresh := flag.String("refresh", "07:00,11:00,14:00,17:00", "comma-separated refresh times")
	flag.Parse()
	menuCache, err := newCache(*cacheDir)
	if err != nil {
		log.Fatalf("initialize cache: %v", err)
	}
	if *cacheDir == "" {
		log.Printf("persistent cache disabled; use --cache-dir to retain responses across restarts")
	} else {
		log.Printf("persistent cache: %s", *cacheDir)
	}
	srv := &server{cache: menuCache, baseURL: strings.TrimRight(*base, "/")}
	if times := parseRefreshTimes(*refresh); len(times) > 0 {
		go srv.runScheduler(times)
	}
	go func() {
		for range time.Tick(24 * time.Hour) {
			srv.cache.evictExpired()
		}
	}()
	addr := fmt.Sprintf("%s:%d", *listen, *port)
	log.Printf("akafoe-openmensa listening on http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, srv))
}
