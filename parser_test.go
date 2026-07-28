package main

import (
	"testing"
	"time"
)

func TestCategories(t *testing.T) {
	meals := []apiMeal{{}}
	meals[0].Source.Title = "Pasta"
	meals[0].Source.Student = 2.5
	meals[0].Source.Employee = 4.4
	meals[0].Source.Guest = 4.4
	meals[0].Source.Allergens = []string{"a", "g"}
	meals[0].Category.Source.Name = "Nudeltheke"
	cats := categories(meals)
	if len(cats) != 1 || cats[0].Title != "Nudeltheke" || len(cats[0].Meals) != 1 {
		t.Fatalf("unexpected categories: %#v", cats)
	}
	m := cats[0].Meals[0]
	if m.StudentPrice != 250 || m.StaffPrice != 440 || m.GuestPrice != 440 {
		t.Fatalf("unexpected prices: %#v", m)
	}
}

func TestWeekKind(t *testing.T) {
	now := timeNowForTest()
	if kind, ok := weekKind(now); !ok || kind != "current" {
		t.Fatalf("current: %q, %t", kind, ok)
	}
}

func TestCachePersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	first, err := newCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	first.set("ruhr-university:2026-07-28", []byte("menu"), time.Hour)

	second, err := newCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := second.get("ruhr-university:2026-07-28"); !ok || string(got) != "menu" {
		t.Fatalf("restored cache entry = %q, %t; want menu, true", got, ok)
	}
}

func timeNowForTest() time.Time { return time.Now() }
