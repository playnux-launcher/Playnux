package sqlite

import (
	"database/sql/driver"
	"strings"
	"unicode"

	modernsqlite "modernc.org/sqlite"
)

func init() {
	modernsqlite.MustRegisterDeterministicScalarFunction("pnx_normalized_title", 1,
		func(_ *modernsqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			value, _ := args[0].(string)
			return normalizedTitle(value), nil
		})
	modernsqlite.MustRegisterCollationUtf8("PNX_NAME", compareNaturalNames)
}

// normalizedTitle mirrors library.normalizedTitle so SQL grouping and Go
// variant loading agree on the game group key.
func normalizedTitle(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	var builder strings.Builder
	space := false
	for _, char := range name {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9', char >= 'à' && char <= 'ÿ':
			builder.WriteRune(char)
			space = false
		default:
			if !space && builder.Len() > 0 {
				builder.WriteByte(' ')
				space = true
			}
		}
	}
	return strings.TrimSpace(builder.String())
}

// compareNaturalNames mirrors library.compareNames for ORDER BY name.
func compareNaturalNames(left, right string) int {
	leftRunes := []rune(strings.ToLower(left))
	rightRunes := []rune(strings.ToLower(right))
	i, j := 0, 0
	for i < len(leftRunes) && j < len(rightRunes) {
		if unicode.IsDigit(leftRunes[i]) && unicode.IsDigit(rightRunes[j]) {
			startLeft, startRight := i, j
			for i < len(leftRunes) && unicode.IsDigit(leftRunes[i]) {
				i++
			}
			for j < len(rightRunes) && unicode.IsDigit(rightRunes[j]) {
				j++
			}
			leftNumber := strings.TrimLeft(string(leftRunes[startLeft:i]), "0")
			rightNumber := strings.TrimLeft(string(rightRunes[startRight:j]), "0")
			if len(leftNumber) != len(rightNumber) {
				if len(leftNumber) < len(rightNumber) {
					return -1
				}
				return 1
			}
			if leftNumber != rightNumber {
				if leftNumber < rightNumber {
					return -1
				}
				return 1
			}
			continue
		}
		if leftRunes[i] != rightRunes[j] {
			if leftRunes[i] < rightRunes[j] {
				return -1
			}
			return 1
		}
		i++
		j++
	}
	if len(leftRunes)-i != len(rightRunes)-j {
		if len(leftRunes)-i < len(rightRunes)-j {
			return -1
		}
		return 1
	}
	if left != right {
		if left < right {
			return -1
		}
		return 1
	}
	return 0
}
