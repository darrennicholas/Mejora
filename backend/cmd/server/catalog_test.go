package main

import "testing"

func TestQueryValidation(t *testing.T) {
	for _, tt := range []struct {
		input string
		valid bool
	}{{"1", true}, {"100", true}, {"0", false}, {"101", false}, {"x", false}} {
		_, err := number(tt.input, 1, 100)
		if (err == nil) != tt.valid {
			t.Errorf("number(%q) validity = %v", tt.input, err == nil)
		}
	}
	for _, tt := range []struct {
		input string
		valid bool
	}{{"10000000-0000-0000-0000-000000000001", true}, {"not-a-uuid", false}, {"10000000-0000-0000-0000-00000000000z", false}} {
		if uuidValid(tt.input) != tt.valid {
			t.Errorf("uuidValid(%q)", tt.input)
		}
	}
}
