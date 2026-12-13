package ats_test

import (
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/ats"
)

func TestCareersSlug(t *testing.T) {
	for slug, want := range map[string]bool{
		"careers.adobe.com/us/en/sitemap.xml":     true,
		"careers.example.com/sitemap.xml":         true,
		"example.com/a_b/c-d~e/site.map.xml":      true,
		"10.0.0.1/sitemap.xml":                    false,
		"localhost/sitemap.xml":                   false,
		"Careers.example.com/sitemap.xml":         false,
		"acme.wd5.myworkdayjobs.com/sitemap.xml":  false,
		"myworkdayjobs.com/sitemap.xml":           false,
		"acme.myworkdaysite.com/sitemap.xml":      false,
		"careers.example.com":                     false,
		"careers.example.com/":                    false,
		"careers.example.com/sitemap.html":        false,
		"careers.example.com/sitemap.xml?a=1":     false,
		"careers.example.com/sitemap.xml#a":       false,
		"careers.example.com/a/../sitemap.xml":    false,
		"careers.example.com//sitemap.xml":        false,
		"careers.example.com/a%2fsitemap.xml":     false,
		"careers.example.com/a b.xml":             false,
		"careers.example.com:8443/sitemap.xml":    false,
		"user@careers.example.com/sitemap.xml":    false,
		"https://careers.example.com/sitemap.xml": false,
	} {
		if got := ats.CareersSlug(slug); got != want {
			t.Errorf("CareersSlug(%q) = %v, want %v", slug, got, want)
		}
	}
}
