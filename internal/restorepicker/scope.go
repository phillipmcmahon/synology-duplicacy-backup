package restorepicker

import (
	"strings"
)

// Scope distinguishes explicit user patterns from literal picker rows. The
// CLI spelling is lossless so copying the final command replays the same scope.
type Scope struct {
	Kind    ScopeKind
	Path    string
	Pattern string
}

type ScopeKind int

const (
	Revision ScopeKind = iota
	File
	Subtree
	Glob
)

// LiteralPath encodes one snapshot path for --path, before shell quoting.
func LiteralPath(name string) string {
	return literalEscaper.Replace(name)
}

var literalEscaper = strings.NewReplacer("\\", "\\\\", "?", "\\?", "*", "\\*")

func ParseScope(value string) Scope {
	if value == "" {
		return Scope{Kind: Revision, Pattern: "(?s)^.*$"}
	}
	var literal, pattern strings.Builder
	pattern.WriteString("(?s)^")
	kind := File
	// Only escape metacharacters. Keep other backslashes verbatim.
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c == '\\' && i+1 < len(value) && strings.IndexByte("\\*?", value[i+1]) >= 0 {
			i++
			c = value[i]
		} else if c == '?' || c == '*' {
			if kind == File && c == '*' && i == len(value)-1 && i > 0 && value[i-1] == '/' {
				kind = Subtree
			} else {
				kind = Glob
			}
			pattern.WriteByte('.')
			if c == '*' {
				pattern.WriteByte('*')
			}
			continue
		}
		literal.WriteByte(c)
		if strings.IndexByte("\\.+*?()|[]{}^$", c) >= 0 {
			pattern.WriteByte('\\')
		}
		pattern.WriteByte(c)
	}
	pattern.WriteByte('$')
	return Scope{Kind: kind, Path: literal.String(), Pattern: pattern.String()}
}
