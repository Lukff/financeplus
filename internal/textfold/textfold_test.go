package textfold

import "testing"

func TestFold(t *testing.T) {
	tests := []struct{ in, want string }{
		{"ALMOÇO", "almoco"},
		{"  Padaria   do  João ", "padaria do joao"},
		{"café", "cafe"}, // decomposed é
		{"Ação & Emoção", "acao & emocao"},
		{"", ""},
		{"   ", ""},
		{"Łódź", "lodz"},
	}
	for _, tt := range tests {
		if got := Fold(tt.in); got != tt.want {
			t.Errorf("Fold(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestContains(t *testing.T) {
	if !Contains("Almoço de domingo", "ALMOCO") || !Contains("almoço", "ÇO") || Contains("almoço", "jantar") {
		t.Error("Contains mismatch")
	}
	if !Contains("abc", "") {
		t.Error("empty needle matches")
	}
}
