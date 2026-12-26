package config

// A tiny TOML subset, enough for tossbox.toml and server.toml: [tables],
// key = value with strings ("basic" and 'literal'), booleans, integers,
// one-line arrays of strings and comments.
// Keeping it here avoids a third-party dependency for a handful of keys.

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Doc is a parsed TOML document: table name -> key -> value.
// Keys outside any table live in table "".
type Doc map[string]map[string]any

// ParseTOML parses the subset described above.
func ParseTOML(src string) (Doc, error) { return parseTOML(src) }

func parseTOML(src string) (Doc, error) {
	doc := Doc{"": {}}
	table := ""
	for n, raw := range strings.Split(src, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' {
			end := strings.IndexByte(line, ']')
			if end < 0 || strings.HasPrefix(line, "[[") {
				return nil, fmt.Errorf("linha %d: tabela inválida", n+1)
			}
			if rest := strings.TrimSpace(line[end+1:]); rest != "" && rest[0] != '#' {
				return nil, fmt.Errorf("linha %d: texto depois da tabela", n+1)
			}
			table = strings.TrimSpace(line[1:end])
			if table == "" {
				return nil, fmt.Errorf("linha %d: tabela sem nome", n+1)
			}
			if doc[table] == nil {
				doc[table] = map[string]any{}
			}
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			return nil, fmt.Errorf("linha %d: esperado chave = valor", n+1)
		}
		key := strings.TrimSpace(line[:eq])
		if len(key) >= 2 && key[0] == '"' && key[len(key)-1] == '"' {
			key = key[1 : len(key)-1]
		}
		val, rest, err := parseValue(strings.TrimSpace(line[eq+1:]))
		if err != nil {
			return nil, fmt.Errorf("linha %d: %v", n+1, err)
		}
		if rest = strings.TrimSpace(rest); rest != "" && rest[0] != '#' {
			return nil, fmt.Errorf("linha %d: texto depois do valor", n+1)
		}
		doc[table][key] = val
	}
	return doc, nil
}

func parseValue(s string) (any, string, error) {
	switch {
	case s == "":
		return nil, "", fmt.Errorf("valor vazio")
	case strings.HasPrefix(s, `"`):
		return parseBasicString(s[1:])
	case strings.HasPrefix(s, "'"):
		end := strings.IndexByte(s[1:], '\'')
		if end < 0 {
			return nil, "", fmt.Errorf("texto sem aspas de fechamento")
		}
		return s[1 : end+1], s[end+2:], nil
	case strings.HasPrefix(s, "["):
		return parseArray(s[1:])
	case strings.HasPrefix(s, "true"):
		return true, s[4:], nil
	case strings.HasPrefix(s, "false"):
		return false, s[5:], nil
	}
	end := strings.IndexAny(s, " \t#")
	if end < 0 {
		end = len(s)
	}
	num := strings.ReplaceAll(s[:end], "_", "")
	i, err := strconv.ParseInt(num, 10, 64)
	if err != nil {
		return nil, "", fmt.Errorf("valor não reconhecido: %q", s[:end])
	}
	return i, s[end:], nil
}

// parseArray reads a one-line array of strings: ["a", 'b'].
func parseArray(s string) (any, string, error) {
	out := []string{}
	for {
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "]") {
			return out, s[1:], nil
		}
		if s == "" {
			return nil, "", fmt.Errorf("lista sem ] de fechamento")
		}
		v, rest, err := parseValue(s)
		if err != nil {
			return nil, "", err
		}
		str, ok := v.(string)
		if !ok {
			return nil, "", fmt.Errorf("listas só podem ter textos")
		}
		out = append(out, str)
		rest = strings.TrimSpace(rest)
		if strings.HasPrefix(rest, ",") {
			rest = rest[1:]
		}
		s = rest
	}
}

func parseBasicString(s string) (any, string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			return b.String(), s[i+1:], nil
		case '\\':
			if i+1 >= len(s) {
				return nil, "", fmt.Errorf("escape incompleto")
			}
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '"', '\\':
				b.WriteByte(s[i])
			case 'u', 'U':
				size := 4
				if s[i] == 'U' {
					size = 8
				}
				if i+1+size > len(s) {
					return nil, "", fmt.Errorf("escape unicode incompleto")
				}
				r, err := strconv.ParseUint(s[i+1:i+1+size], 16, 32)
				if err != nil {
					return nil, "", fmt.Errorf("escape unicode inválido")
				}
				b.WriteRune(rune(r))
				i += size
			default:
				return nil, "", fmt.Errorf("escape desconhecido \\%c", s[i])
			}
		default:
			b.WriteByte(c)
		}
	}
	return nil, "", fmt.Errorf("texto sem aspas de fechamento")
}

// quote writes s as a TOML basic string.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f || r == utf8.RuneError {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
