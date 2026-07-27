package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

const apiURL = "https://akafoe.studylife.org/api/meal-plans"

// CanteenInfo is the static OpenMensa metadata for an AKAFOE food outlet.
type CanteenInfo struct {
	ID, Name, Address, City string
	Latitude, Longitude     float64
	Hours                   [7]string
}

// These are the AKAFOE outlets that publish meals through its menu API.
// The UUIDs are the API's stable canteen IDs (not its older numeric IDs).
var canteenInfoMap = map[string]CanteenInfo{
	"rub-mensa":                  {"a0f40678-5e86-4ae4-9ff1-ae1e9e25934b", "RUB Mensa", "Universitätsstraße 150, 44801 Bochum", "Bochum", 51.4443, 7.2613, [7]string{"11:00-14:30", "11:00-14:30", "11:00-14:30", "11:00-14:30", "11:00-14:00", "", ""}},
	"rote-bete":                  {"a0f4067a-78d2-42c2-a3de-1006cf571dea", "Rote Bete", "Universitätsstraße 150, 44801 Bochum", "Bochum", 51.4443, 7.2613, [7]string{"11:00-14:30", "11:00-14:30", "11:00-14:30", "11:00-14:30", "11:00-14:00", "", ""}},
	"menseria-zentralcampus":     {"a0f40678-c8f1-48b1-806e-9d2584a2a771", "Menseria am Zentralcampus", "Am Hochschulcampus 1, 44801 Bochum", "Bochum", 51.4486, 7.2696, [7]string{"11:00-14:15", "11:00-14:15", "11:00-14:15", "11:00-14:15", "11:00-14:00", "", ""}},
	"mensa-gesundheitscampus":    {"a0f4067a-8d7b-4d1c-893d-5bd8dcf5e2f6", "Mensa am Gesundheitscampus", "Gesundheitscampus 6-8, 44801 Bochum", "Bochum", 51.4501, 7.2648, [7]string{"11:30-14:30", "11:30-14:30", "11:30-14:30", "11:30-14:30", "11:30-14:30", "", ""}},
	"menseria-thga":              {"a0f40679-f37d-424f-9e17-f1ca9815f91f", "Menseria der TH Georg Agricola", "Herner Straße 45, 44787 Bochum", "Bochum", 51.4902, 7.2186, [7]string{"08:00-14:30", "08:00-14:30", "08:00-14:30", "08:00-14:30", "08:00-14:00", "", ""}},
	"mensa-wh-gelsenkirchen":     {"a0f4067a-6436-4928-a0f2-bfdb8afea1af", "Mensa der WH Gelsenkirchen", "Neidenburger Straße 43, 45897 Gelsenkirchen", "Gelsenkirchen", 51.5704, 7.0319, [7]string{"11:00-14:15", "11:00-14:15", "11:00-14:15", "11:00-14:15", "11:00-14:00", "", ""}},
	"menseria-wh-recklinghausen": {"a0f4067a-a9ec-429d-9a08-5df9cabcda31", "Menseria der WH Recklinghausen", "August-Schmidt-Ring 10, 45665 Recklinghausen", "Recklinghausen", 51.5787, 7.2057, [7]string{"08:00-14:00", "08:00-14:00", "08:00-14:00", "08:00-14:00", "08:00-13:30", "", ""}},
	"mensa-wh-bocholt":           {"a0f4067a-c5e8-4c23-b675-135cbbfa6616", "Mensa der WH Bocholt", "Münsterstraße 265, 46397 Bocholt", "Bocholt", 51.8387, 6.6154, [7]string{"07:30-14:30", "07:30-14:30", "07:30-14:30", "07:30-14:30", "07:30-14:30", "", ""}},
	"mensa-evh":                  {"a0f4067a-4f2b-4619-94f8-0f6a872e8395", "Mensa der EvH Bochum", "Immanuel-Kant-Straße 18-20, 44803 Bochum", "Bochum", 51.4583, 7.2515, [7]string{"11:30-14:15", "11:30-14:15", "11:30-14:15", "11:30-14:15", "11:30-13:30", "", ""}},
}

type Meal struct {
	Title                                string
	Allergens, Additives                 []string
	StudentPrice, StaffPrice, GuestPrice int
}
type Category struct {
	Title string
	Meals []*Meal
}

type weekResponse struct {
	StartDate, EndDate string   `json:"start_date"`
	Days               []apiDay `json:"days"`
}
type apiDay struct {
	Date  string    `json:"date"`
	Meals []apiMeal `json:"meals"`
}
type apiMeal struct {
	Source struct {
		Title     string   `json:"title"`
		Allergens []string `json:"allergens"`
		Additives []string `json:"additives"`
		Student   float64  `json:"price_student"`
		Employee  float64  `json:"price_employee"`
		Guest     float64  `json:"price_guest"`
	} `json:"source"`
	Category struct {
		Source struct {
			Name string `json:"name"`
		} `json:"source"`
	} `json:"category"`
}

func weekKind(date time.Time) (string, bool) {
	now := time.Now()
	monday := time.Date(now.Year(), now.Month(), now.Day()-((int(now.Weekday())+6)%7), 0, 0, 0, 0, now.Location())
	target := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, date.Location())
	switch {
	case target.Before(monday) && target.AddDate(0, 0, 7).After(monday):
		return "previous", true
	case target.Before(monday.AddDate(0, 0, 7)):
		return "current", true
	case target.Before(monday.AddDate(0, 0, 14)):
		return "next", true
	default:
		return "", false
	}
}

// FetchMenu returns a requested day's categories. AKAFOE publishes the previous,
// current and next weeks; dates outside that window are correctly represented as closed.
func FetchMenu(canteen, date string) ([]*Category, error) {
	info, ok := canteenInfoMap[canteen]
	if !ok {
		return nil, fmt.Errorf("unknown canteen %q", canteen)
	}
	target, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		return nil, err
	}
	kind, available := weekKind(target)
	if !available {
		return nil, nil
	}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/week/%s?canteen_id=%s", apiURL, kind, info.ID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("upstream returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var week weekResponse
	if err := json.NewDecoder(resp.Body).Decode(&week); err != nil {
		return nil, fmt.Errorf("parse json: %w", err)
	}
	for _, day := range week.Days {
		if strings.HasPrefix(day.Date, date) {
			return categories(day.Meals), nil
		}
	}
	return nil, nil
}

func categories(meals []apiMeal) []*Category {
	byName := map[string]*Category{}
	for _, raw := range meals {
		name := raw.Category.Source.Name
		if name == "" {
			name = "Sonstiges"
		}
		cat := byName[name]
		if cat == nil {
			cat = &Category{Title: name}
			byName[name] = cat
		}
		m := raw.Source
		cat.Meals = append(cat.Meals, &Meal{Title: m.Title, Allergens: m.Allergens, Additives: m.Additives, StudentPrice: int(m.Student*100 + .5), StaffPrice: int(m.Employee*100 + .5), GuestPrice: int(m.Guest*100 + .5)})
	}
	result := make([]*Category, 0, len(byName))
	for _, cat := range byName {
		result = append(result, cat)
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Title < result[j].Title })
	return result
}
