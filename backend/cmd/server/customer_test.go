package main

import "testing"

func TestCents(t *testing.T) {
	for _, v := range []struct {
		s     string
		n     int64
		valid bool
	}{{"15000.00", 1500000, true}, {"12.3", 1230, true}, {"0", 0, true}, {"1.234", 0, false}, {"-1", 0, false}, {"abc", 0, false}, {"99999999999", 0, false}} {
		n, e := cents(v.s)
		if (e == nil) != v.valid || v.valid && n != v.n {
			t.Errorf("cents(%q)=%d,%v", v.s, n, e)
		}
	}
}
