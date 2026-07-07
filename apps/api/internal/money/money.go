// Package money formats cent amounts into user-facing dollar strings with
// thousands separators, e.g. 123456 -> "$1,234.56".
package money

import (
	"fmt"
	"strings"
)

// FormatCents renders cents as a "$" prefixed string with comma grouping and
// two decimal places, e.g. 123456 -> "$1,234.56", -50000 -> "-$500.00".
func FormatCents(cents int) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	whole := fmt.Sprintf("%d.%02d", cents/100, cents%100)
	parts := strings.SplitN(whole, ".", 2)

	intPart := parts[0]
	var grouped []byte
	n := len(intPart)
	for i := 0; i < n; i++ {
		if i > 0 && (n-i)%3 == 0 {
			grouped = append(grouped, ',')
		}
		grouped = append(grouped, intPart[i])
	}

	sign := ""
	if neg {
		sign = "-"
	}
	return fmt.Sprintf("%s$%s.%s", sign, grouped, parts[1])
}
