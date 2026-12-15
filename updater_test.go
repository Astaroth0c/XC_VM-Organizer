package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseNumericVersion(t *testing.T) {
	tests := []struct {
		input string
		valid bool
	}{
		{"0.1.68", true},
		{"v0.1.68", true},
		{"  v1.20.3 ", true},
		{"", false},
		{"v", false},
		{"1..2", false},
		{"1.2-beta", false},
		{"1.2/3", false},
	}
	for _, tt := range tests {
		_, got := parseNumericVersion(tt.input)
		if got != tt.valid {
			t.Errorf("parseNumericVersion(%q) valid=%v, want %v", tt.input, got, tt.valid)
		}
	}
}

func TestIsNewerVersion(t *testing.T) {
	tests := []struct {
		latest, current string
		want            bool
	}{
		{"0.1.69", "0.1.68", true},
		{"v0.2.0", "0.1.99", true},
		{"0.1.68.1", "0.1.68", true},
		{"0.1.68", "0.1.68", false},
		{"0.1.67", "0.1.68", false},
		{"invalid", "0.1.68", false},
		{"0.1.69", "dev", false},
	}
	for _, tt := range tests {
		if got := isNewerVersion(tt.latest, tt.current); got != tt.want {
			t.Errorf("isNewerVersion(%q, %q)=%v, want %v", tt.latest, tt.current, got, tt.want)
		}
	}
}

func TestSafeReleaseAsset(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"https://github.com/Astaroth0c/XC_VM-Organizer/releases/download/v0.1.68/XC_VM-Organizer-Setup.exe", true},
		{"http://github.com/Astaroth0c/XC_VM-Organizer/releases/download/v0.1.68/file.exe", false},
		{"https://evil.example/Astaroth0c/XC_VM-Organizer/releases/download/v0.1.68/file.exe", false},
		{"https://github.com.evil.example/Astaroth0c/XC_VM-Organizer/releases/download/v0.1.68/file.exe", false},
		{"https://user:pass@github.com/Astaroth0c/XC_VM-Organizer/releases/download/v0.1.68/file.exe", false},
		{"https://github.com/other/repo/releases/download/v0.1.68/file.exe", false},
	}
	for _, tt := range tests {
		if got := safeReleaseAsset(tt.url); got != tt.want {
			t.Errorf("safeReleaseAsset(%q)=%v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestAllowedReleaseRedirect(t *testing.T) {
	allowed := []string{
		"https://github.com/Astaroth0c/XC_VM-Organizer/releases/download/v0.1.68/file.exe",
		"https://release-assets.githubusercontent.com/example",
		"https://objects.githubusercontent.com/example",
	}
	for _, raw := range allowed {
		u, err := url.Parse(raw)
		if err != nil || !allowedReleaseRedirect(u) {
			t.Errorf("expected redirect to be allowed: %s", raw)
		}
	}
	blocked := []string{
		"http://release-assets.githubusercontent.com/example",
		"https://evil.example/file.exe",
		"https://github.com.evil.example/file.exe",
		"https://user:pass@github.com/file.exe",
	}
	for _, raw := range blocked {
		u, err := urlParse(raw)
		if err != nil {
			t.Fatalf("parse %s: %v", raw, err)
		}
		if allowedReleaseRedirect(u) {
			t.Errorf("expected redirect to be blocked: %s", raw)
		}
	}
}

func TestChecksumForAsset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "SHA256SUMS.txt")
	const checksum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := os.WriteFile(path, []byte(checksum+"  XC_VM-Organizer-Setup.exe\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := checksumForAsset(path, "XC_VM-Organizer-Setup.exe")
	if err != nil || got != checksum {
		t.Fatalf("checksumForAsset()=(%q,%v), want (%q,nil)", got, err, checksum)
	}
	if _, err := checksumForAsset(path, "other.exe"); err == nil {
		t.Fatal("expected missing asset checksum to fail")
	}
}
