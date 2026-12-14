package launcher

import (
	"fmt"
	"strings"
	"unicode"
)

// ParseCommandLine splits a launch command into argv without invoking a shell.
// Quotes and backslash escapes group arguments; variables, pipes, redirects,
// and command substitutions are passed literally and are never evaluated.
func ParseCommandLine(input string) ([]string, error) {
	var args []string
	var token strings.Builder
	var quote rune
	escaped, started := false, false
	for _, r := range input {
		if escaped {
			token.WriteRune(r)
			escaped, started = false, true
			continue
		}
		if quote == '\'' {
			if r == '\'' {
				quote = 0
			} else {
				token.WriteRune(r)
			}
			started = true
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped, started = true, true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				token.WriteRune(r)
			}
			started = true
			continue
		}
		if r == '\'' || r == '"' {
			quote, started = r, true
			continue
		}
		if unicode.IsSpace(r) {
			if started {
				args = append(args, token.String())
				token.Reset()
				started = false
			}
			continue
		}
		token.WriteRune(r)
		started = true
	}
	if escaped {
		return nil, fmt.Errorf("launch command ends with an incomplete escape")
	}
	if quote != 0 {
		return nil, fmt.Errorf("launch command has an unclosed quote")
	}
	if started {
		args = append(args, token.String())
	}
	if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
		return nil, fmt.Errorf("launch command is empty")
	}
	return args, nil
}

// FormatCommandLine creates editable text that ParseCommandLine can round-trip.
func FormatCommandLine(args []string) string {
	formatted := make([]string, len(args))
	for i, arg := range args {
		if arg != "" && strings.IndexFunc(arg, func(r rune) bool { return unicode.IsSpace(r) || r == '\\' || r == '"' || r == '\'' }) < 0 {
			formatted[i] = arg
			continue
		}
		formatted[i] = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(arg) + `"`
	}
	return strings.Join(formatted, " ")
}
