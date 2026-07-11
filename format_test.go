package main

import "testing"

func TestHumanBytes(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "0B"},
		{500, "500B"},
		{5371, "5.2KB"},
		{1048576, "1.0MB"},
		{1610612736, "1.5GB"},
	}
	for _, tt := range tests {
		if got := humanBytes(tt.in); got != tt.want {
			t.Errorf("humanBytes(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestHumanSpeed(t *testing.T) {
	if got := humanSpeed(0); got != "—" {
		t.Errorf("humanSpeed(0) = %q, want —", got)
	}
	if got := humanSpeed(1024); got != "1.0KB/s" {
		t.Errorf("humanSpeed(1024) = %q, want 1.0KB/s", got)
	}
}

func TestHumanETA(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "—"},
		{5, "5s"},
		{65, "1m05s"},
		{3665, "1h01m"},
	}
	for _, tt := range tests {
		if got := humanETA(tt.in); got != tt.want {
			t.Errorf("humanETA(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestAtoi(t *testing.T) {
	tests := []struct {
		in   string
		want int64
	}{
		{"123", 123},
		{"", 0},
		{"nope", 0},
	}
	for _, tt := range tests {
		if got := atoi(tt.in); got != tt.want {
			t.Errorf("atoi(%q) = %d, want %d", tt.in, got, tt.want)
		}
	}
}
