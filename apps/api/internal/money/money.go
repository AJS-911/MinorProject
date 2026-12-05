package money

import (
	"strconv"
	"strings"
)

func Rupees(amount int) string {
	digits := strconv.Itoa(amount)
	if len(digits) <= 3 {
		return "₹" + digits
	}

	head, lastThree := digits[:len(digits)-3], digits[len(digits)-3:]
	var groups []string
	for len(head) > 2 {
		groups = append([]string{head[len(head)-2:]}, groups...)
		head = head[:len(head)-2]
	}
	if head != "" {
		groups = append([]string{head}, groups...)
	}
	return "₹" + strings.Join(groups, ",") + "," + lastThree
}
