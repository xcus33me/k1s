package config

import "testing"

func TestProdContextMatchingAndFavorites(t *testing.T) {
	cfg := Default()
	if !cfg.IsProdContext("prod-eu-west") {
		t.Error("expected prod-eu-west to match prodContexts")
	}
	if !cfg.IsProdContext("aws-PRODUCTION-us") {
		t.Error("expected case-insensitive production match")
	}
	if cfg.IsProdContext("staging-us-east") {
		t.Error("did not expect staging-us-east to match prodContexts")
	}

	cfg.RecordFavoriteNamespace("prod-eu-west", "payments")
	cfg.RecordFavoriteNamespace("prod-eu-west", "payments") // dedup
	favs := cfg.FavoritesForContext("prod-eu-west")
	seen := 0
	for _, f := range favs {
		if f == "payments" {
			seen++
		}
	}
	if seen != 1 {
		t.Fatalf("expected payments exactly once in favorites, got %v", favs)
	}
}
