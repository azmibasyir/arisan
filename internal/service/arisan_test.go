package service

import (
	"testing"
	"time"
)

func at(raw string) time.Time {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		panic(err)
	}
	return t.UTC()
}

func TestNextDrawAfterAdvanceWeeklyAndBiweekly(t *testing.T) {
	got, err := NextDrawAfter("2026-01-01T00:00:00.000Z", "weekly", at("2026-01-02T00:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if got != "2026-01-08T00:00:00.000Z" {
		t.Fatalf("weekly: got %s", got)
	}
	got, err = NextDrawAfter("2026-01-01T00:00:00.000Z", "biweekly", at("2026-01-02T00:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if got != "2026-01-15T00:00:00.000Z" {
		t.Fatalf("biweekly: got %s", got)
	}
}

func TestNextDrawAfterSkipsPastPeriods(t *testing.T) {
	got, err := NextDrawAfter("2026-01-01T00:00:00.000Z", "weekly", at("2026-01-20T00:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if got != "2026-01-22T00:00:00.000Z" {
		t.Fatalf("got %s", got)
	}
}

func TestNextDrawAfterKeepsMonthEndAnchor(t *testing.T) {
	got, err := NextDrawAfter("2026-01-31T00:00:00.000Z", "monthly", at("2026-03-05T00:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if got != "2026-03-31T00:00:00.000Z" {
		t.Fatalf("month-end clamp: got %s", got)
	}
	got, err = NextDrawAfter("2026-12-15T00:00:00.000Z", "monthly", at("2026-12-20T00:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if got != "2027-01-15T00:00:00.000Z" {
		t.Fatalf("cross-year: got %s", got)
	}
}

func TestNextDrawAfterRejectsUnknownCadence(t *testing.T) {
	if _, err := NextDrawAfter("2026-01-01T00:00:00.000Z", "daily", at("2026-01-02T00:00:00Z")); err == nil {
		t.Fatal("expected error for unknown cadence")
	}
}

func TestParseRFC3339UTCNormalizes(t *testing.T) {
	got, err := parseRFC3339UTC("2026-01-01T07:00:00+07:00")
	if err != nil {
		t.Fatal(err)
	}
	if got != "2026-01-01T00:00:00.000Z" {
		t.Fatalf("got %s", got)
	}
	if _, err := parseRFC3339UTC("2026-01-01"); err == nil {
		t.Fatal("expected error for date-only input")
	}
}
