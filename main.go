package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

const cacheTTL = 365 * 24 * time.Hour

type cacheEntry struct {
	data    []byte
	expires time.Time
}
type cache struct {
	mu    sync.RWMutex
	items map[string]cacheEntry
}

func newCache() *cache { return &cache{items: make(map[string]cacheEntry)} }
func (c *cache) get(key string) ([]byte, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.items[key]
	return e.data, ok && time.Now().Before(e.expires)
}
func (c *cache) set(key string, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[key] = cacheEntry{data, time.Now().Add(cacheTTL)}
}
func (c *cache) evictExpired() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.items {
		if time.Now().After(e.expires) {
			delete(c.items, k)
		}
	}
}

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
		s.cache.set(key, data)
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
		s.handleList(w)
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
func (s *server) handleList(w http.ResponseWriter) {
	names := make([]string, 0, len(canteenInfoMap))
	for slug := range canteenInfoMap {
		names = append(names, slug)
	}
	sort.Strings(names)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	for _, slug := range names {
		fmt.Fprintf(w, "%s\n", slug)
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
	refresh := flag.String("refresh", "07:00,11:00,14:00,17:00", "comma-separated refresh times")
	flag.Parse()
	srv := &server{cache: newCache(), baseURL: strings.TrimRight(*base, "/")}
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
