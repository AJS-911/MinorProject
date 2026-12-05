package money

import "testing"

func TestRupeesUsesIndianGrouping(t *testing.T) {
	cases := map[int]string{0: "₹0", 999: "₹999", 1999: "₹1,999", 54999: "₹54,999", 1234567: "₹12,34,567"}
	for amount, want := range cases {
		if got := Rupees(amount); got != want {
			t.Errorf("Rupees(%d) = %s, want %s", amount, got, want)
		}
	}
}
