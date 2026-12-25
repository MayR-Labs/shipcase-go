// Package envfile reads .env files
package envfile

import (
	"fmt"
	"os"
	"strings"
)

// Read reads NAME=value lines. A value in quotes can go over several
// lines, and in double quotes \n is a new line.
func Read(path string) (map[string]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	env, line, err := Parse(string(b))
	if err != nil {
		return nil, fmt.Errorf("%s, line %d: %w", path, line, err)
	}
	return env, nil
}

// Parse reads the text of a .env file, and tells the line of a mistake
func Parse(s string) (env map[string]string, line int, err error) {
	env = map[string]string{}
	s = strings.ReplaceAll(strings.TrimPrefix(s, "\ufeff"), "\r\n", "\n")
	total := strings.Count(s, "\n") + 1
	for s != "" {
		line = total - strings.Count(s, "\n")
		text, rest, _ := strings.Cut(s, "\n")
		if t := strings.TrimSpace(text); t == "" || t[0] == '#' {
			s = rest
			continue
		}
		name, value, ok := strings.Cut(text, "=")
		name = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "export "))
		if !ok || name == "" || strings.ContainsAny(name, " \t\"'") {
			return nil, line, fmt.Errorf("%q should look like NAME=value", name)
		}
		value = strings.TrimSpace(value)
		if value != "" && strings.ContainsRune("\"'`", rune(value[0])) {
			quote := value[0]
			from := strings.Index(s, "=") + 1
			from += strings.IndexByte(s[from:], quote) + 1
			end := closing(s[from:], quote)
			if end < 0 {
				return nil, line, fmt.Errorf("%s has no closing %c", name, quote)
			}
			value = s[from : from+end]
			_, rest, _ = strings.Cut(s[from+end+1:], "\n")
			if quote == '"' {
				value = strings.NewReplacer(`\n`, "\n", `\r`, "\r", `\"`, `"`, `\\`, `\`).Replace(value)
			}
		} else if i := strings.Index(value, " #"); i >= 0 {
			value = strings.TrimSpace(value[:i])
		} else if strings.HasPrefix(value, "#") {
			value = ""
		}
		env[name] = value
		s = rest
	}
	return env, 0, nil
}

// closing finds the quote that ends a value. Only double quotes can have \"
// inside.
func closing(s string, quote byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == quote {
			return i
		}
		if s[i] == '\\' && quote == '"' {
			i++
		}
	}
	return -1
}
