package git

import (
	"bytes"
	"strings"
)

// IsImagePath reports whether a path names an image supported by the viewer.
func IsImagePath(p string) bool {
	base := p[strings.LastIndexByte(p, '/')+1:]
	dot := strings.LastIndexByte(base, '.')
	if dot <= 0 {
		return false
	}
	switch strings.ToLower(base[dot+1:]) {
	case "png", "jpg", "jpeg", "gif", "webp", "bmp", "ico", "svg", "avif":
		return true
	}
	return false
}

// LooksBinary applies Git's NUL-byte heuristic to at most limit bytes.
func LooksBinary(b []byte, limit int) bool {
	return limit > 0 && bytes.IndexByte(b[:min(limit, len(b))], 0) >= 0
}

// UnquoteGitPath decodes Git's C escapes and octal UTF-8 bytes.
func UnquoteGitPath(s string) string {
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return s
	}
	s = s[1 : len(s)-1]
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' && i+1 < len(s) {
			i++
			c = s[i]
			switch c {
			case 'a':
				c = '\a'
			case 'b':
				c = '\b'
			case 't':
				c = '\t'
			case 'n':
				c = '\n'
			case 'v':
				c = '\v'
			case 'f':
				c = '\f'
			case 'r':
				c = '\r'
			default:
				if c >= '0' && c <= '7' {
					c -= '0'
					for end := min(len(s), i+3); i+1 < end && s[i+1] >= '0' && s[i+1] <= '7'; {
						i++
						c = c*8 + s[i] - '0'
					}
				}
			}
		}
		b.WriteByte(c)
	}
	return strings.ToValidUTF8(b.String(), "\uFFFD")
}

// ReadPathToken reads a path starting at byte offset from and returns the offset just after it.
func ReadPathToken(s string, from int) (value string, end int, ok bool) {
	if from < 0 || from >= len(s) {
		return "", 0, false
	}
	if s[from] != '"' {
		value, _, _ = strings.Cut(s[from:], " ")
		return value, from + len(value), true
	}
	for i := from + 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return UnquoteGitPath(s[from : i+1]), i + 1, true
		}
	}
	return "", 0, false
}

// ParseGitHeaderPaths reads the best available paths from a diff --git header.
func ParseGitHeaderPaths(rest string) (old, new string) {
	if strings.HasPrefix(rest, `"`) || strings.Contains(rest, ` "`) {
		if a, end, ok := ReadPathToken(rest, 0); ok {
			if b, _, ok := ReadPathToken(rest, end+1); ok {
				return strings.TrimPrefix(a, "a/"), strings.TrimPrefix(b, "b/")
			}
		}
	}
	// An unquoted path may itself contain " b/". Try equal halves first.
	if len(rest) > 5 && (len(rest)-5)%2 == 0 && strings.HasPrefix(rest, "a/") {
		mid := (len(rest)-5)/2 + 2
		if rest[mid:mid+3] == " b/" && rest[2:mid] == rest[mid+3:] {
			return rest[2:mid], rest[2:mid]
		}
	}
	if a, b, ok := strings.Cut(rest, " b/"); ok && a != "" {
		return strings.TrimPrefix(a, "a/"), b
	}
	return "", ""
}
