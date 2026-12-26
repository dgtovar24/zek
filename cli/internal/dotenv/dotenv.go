// Package dotenv lee y escribe archivos .env igual que la aplicación web. Los
// casos compartidos están en docs/dotenv-vectors.json.
package dotenv

import (
	"regexp"
	"strings"
)

// Entry es una variable.
type Entry struct{ Key, Value string }

var (
	name    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	head    = regexp.MustCompile(`^\s*(?:export\s+)?([^\s=#]+)\s*=[ \t]*`)
	blank   = regexp.MustCompile(`^\s*(#|$)`)
	trailer = regexp.MustCompile(`^\s*(#.*)?$`)
	comment = regexp.MustCompile(`(^|\s)#.*$`)
	plain   = regexp.MustCompile(`^[\w./:@%+,=-]*$`)
	toBody  = strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`", "\n", `\n`, "\r", `\r`)
)

// ValidName indica si s sirve como nombre de variable de entorno.
func ValidName(s string) bool { return name.MatchString(s) }

// Parse devuelve las variables y los números de las líneas que no entiende.
func Parse(text string) (entries []Entry, invalid []int) {
	src := strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	at := map[string]int{}
	set := func(k, v string) {
		if i, ok := at[k]; ok {
			entries[i].Value = v // gana la última, como en un shell
			return
		}
		at[k] = len(entries)
		entries = append(entries, Entry{k, v})
	}
	for line := 1; src != ""; line++ {
		raw, rest, _ := strings.Cut(src, "\n")
		if blank.MatchString(raw) {
			src = rest
			continue
		}
		m := head.FindStringSubmatch(raw)
		if m == nil || !ValidName(m[1]) {
			invalid = append(invalid, line)
			src = rest
			continue
		}
		value := src[len(m[0]):]
		if value == "" || !strings.ContainsRune("\"'`", rune(value[0])) {
			set(m[1], strings.TrimSpace(comment.ReplaceAllString(raw[len(m[0]):], "")))
			src = rest
			continue
		}
		v, after, ok := quoted(value)
		tail, next, _ := strings.Cut(after, "\n")
		if !ok || !trailer.MatchString(tail) {
			invalid = append(invalid, line) // comillas sin cerrar o texto detrás
			src = rest
			continue
		}
		set(m[1], v)
		line += strings.Count(value[:len(value)-len(after)], "\n")
		src = next
	}
	return entries, invalid
}

// quoted lee un valor entre comillas y devuelve lo que queda detrás.
func quoted(s string) (value, after string, ok bool) {
	q := s[0]
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] == q:
			return b.String(), s[i+1:], true
		case q == '"' && s[i] == '\\' && i+1 < len(s):
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case '"', '\\', '$', '`':
				b.WriteByte(s[i])
			default:
				b.WriteByte('\\')
				b.WriteByte(s[i])
			}
		default:
			b.WriteByte(s[i])
		}
	}
	return "", "", false
}

// Format escribe solo las comillas necesarias, y de modo que Parse lo lea igual.
func Format(entries []Entry) string {
	var b strings.Builder
	for _, e := range entries {
		v := e.Value
		switch {
		case plain.MatchString(v):
		case !strings.ContainsAny(v, "'\n\r"):
			v = "'" + v + "'"
		default:
			v = `"` + toBody.Replace(v) + `"`
		}
		b.WriteString(e.Key + "=" + v + "\n")
	}
	return b.String()
}
