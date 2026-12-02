package main

import "testing"

func TestNormalize(t *testing.T) {
	got, err := normalize(" example.com ")
	if err != nil {
		t.Fatal(err)
	}
	if got != "https://example.com/" {
		t.Fatalf("got %q", got)
	}
}

func TestRejectInvalidTargets(t *testing.T) {
	for _, target := range []string{"ftp://example.com", "https://user:pass@example.com", "://bad"} {
		if _, err := normalize(target); err == nil {
			t.Errorf("accepted %q", target)
		}
	}
}

func TestDeduplicateTargets(t *testing.T) {
	got, err := normalizeAll([]string{"example.com", "https://example.com/", "https://api.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 targets, got %d", len(got))
	}
}

func TestRequiresTarget(t *testing.T) {
	if _, err := normalizeAll([]string{"", " "}); err == nil {
		t.Fatal("expected error")
	}
}
