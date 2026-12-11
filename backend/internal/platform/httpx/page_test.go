package httpx

import (
	"net/url"
	"testing"
)

func TestParsePage(t *testing.T) {
	p, err := ParsePage(url.Values{}, 50, 200)
	if err != nil || p.Limit != 50 || p.After != 0 || p.Paged {
		t.Fatalf("default: %+v %v", p, err)
	}
	p, err = ParsePage(url.Values{"limit": {"25"}, "cursor": {"9"}}, 50, 200)
	if err != nil || p.Limit != 25 || p.After != 9 || !p.Paged {
		t.Fatalf("explicit: %+v %v", p, err)
	}
	for _, q := range []url.Values{{"limit": {"0"}}, {"limit": {"201"}}, {"limit": {"x"}}, {"cursor": {"-1"}}, {"cursor": {"abc"}}} {
		if _, err := ParsePage(q, 50, 200); err == nil {
			t.Fatalf("want error for %v", q)
		}
	}
}

func TestPageTrim(t *testing.T) {
	p := Page{Limit: 2}
	ids := []int64{30, 20, 10}
	keep, next := p.Trim(3, func(i int) int64 { return ids[i] })
	if keep != 2 || next == nil || *next != "20" {
		t.Fatalf("more: %d %v", keep, next)
	}
	keep, next = p.Trim(2, func(i int) int64 { return ids[i] })
	if keep != 2 || next != nil {
		t.Fatalf("last: %d %v", keep, next)
	}
}

func TestPageWindow(t *testing.T) {
	lo, hi, next := Page{}.Window(7)
	if lo != 0 || hi != 7 || next != nil {
		t.Fatalf("unpaged: %d %d %v", lo, hi, next)
	}
	p := Page{Limit: 3, Paged: true}
	lo, hi, next = p.Window(7)
	if lo != 0 || hi != 3 || next == nil || *next != "3" {
		t.Fatalf("first: %d %d %v", lo, hi, next)
	}
	p.After = 6
	lo, hi, next = p.Window(7)
	if lo != 6 || hi != 7 || next != nil {
		t.Fatalf("last: %d %d %v", lo, hi, next)
	}
	p.After = 99
	lo, hi, next = p.Window(7)
	if lo != 7 || hi != 7 || next != nil {
		t.Fatalf("beyond: %d %d %v", lo, hi, next)
	}
}
