package ui

import (
	"testing"
)

func TestNewViewState(t *testing.T) {
	s := NewViewState()
	if s.current != ListView {
		t.Errorf("current = %v, want ListView", s.current)
	}
	if s.Confirming() {
		t.Error("the confirmation is open at the start")
	}
}

func TestViewState_SetView(t *testing.T) {
	s := NewViewState()

	s.SetView(DetailView)
	if s.current != DetailView {
		t.Errorf("current = %v, want DetailView", s.current)
	}
}

func TestViewState_OpenConfirm(t *testing.T) {
	s := NewViewState()

	s.OpenConfirm([]File{{}, {}})
	if !s.Confirming() {
		t.Error("confirmation should be open")
	}
	if len(s.confirmation.files) != 2 {
		t.Errorf("files = %d, want 2", len(s.confirmation.files))
	}

	s.CloseConfirm()
	if s.Confirming() {
		t.Error("confirmation should be closed")
	}
}

func TestViewType_String(t *testing.T) {
	tests := []struct {
		v    ViewType
		want string
	}{
		{ListView, "list view"},
		{DetailView, "detail view"},
		{Quitting, "quit"},
		{ViewType(99), "unknown"},
	}

	for _, tt := range tests {
		if got := tt.v.String(); got != tt.want {
			t.Errorf("ViewType(%d).String() = %q, want %q", tt.v, got, tt.want)
		}
	}
}
