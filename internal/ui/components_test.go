package ui

import "testing"

func TestIsImageFile(t *testing.T) {
	tests := []struct {
		mimeType string
		want     bool
	}{
		{"image/png", true},
		{"image/jpeg", true},
		{"image/gif", true},
		{"text/plain", false},
		{"application/json", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.mimeType, func(t *testing.T) {
			if got := isImageFile(tt.mimeType); got != tt.want {
				t.Errorf("isImageFile(%q) = %v, want %v", tt.mimeType, got, tt.want)
			}
		})
	}
}
