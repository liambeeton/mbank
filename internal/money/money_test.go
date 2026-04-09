package money

import "testing"

func TestParseCents(t *testing.T) {
	cents, err := ParseCents(1025)
	if err != nil {
		t.Fatalf("ParseCents() returned error: %v", err)
	}
	if got, want := cents, Cents(1025); got != want {
		t.Fatalf("ParseCents() = %v, want %v", got, want)
	}
}

func TestParseCentsRejectsNonPositiveValues(t *testing.T) {
	_, err := ParseCents(0)
	if err == nil {
		t.Fatal("ParseCents() error = nil, want validation error")
	}
}

func TestCentsFloat64(t *testing.T) {
	if got, want := Cents(105).Float64(), 1.05; got != want {
		t.Fatalf("Float64() = %v, want %v", got, want)
	}
}
