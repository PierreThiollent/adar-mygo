package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

// historyCursor keeps the draft while browsing older commands.
type historyCursor struct {
	index int
	draft string
}

type paletteStorage interface {
	get(key string) string
	set(key, value string)
}

func pushHistory(list []string, entry string, limit int) []string {
	entry = strings.TrimSpace(entry)
	out := slices.Clone(list)
	if entry == "" {
		return out
	}
	out = slices.DeleteFunc(out, func(s string) bool { return s == entry })
	out = append(out, entry)
	if limit <= 0 {
		return []string{}
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

func navigateHistory(history []string, cursor historyCursor, dir int, current string) (historyCursor, string) {
	if cursor.index >= len(history) {
		cursor.draft = current
	}
	cursor.index = max(0, min(len(history), cursor.index+dir))
	if cursor.index == len(history) {
		return cursor, cursor.draft
	}
	return cursor, history[cursor.index]
}

var (
	secretConfig   = regexp.MustCompile(`(?i)^(http\.(?:[^\s=]*\.)?extraheader|credential\.[^\s=]*)$`)
	urlCredentials = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s/@'"]+@`)
	authHeader     = regexp.MustCompile(`(?i)(authorization:\s*(?:basic|bearer)\s+|private-token:\s*)[^\s'"]+`)
)

// A bare HTTP username can itself be a token. SSH usernames alone are public.
func maskURL(match string) string {
	scheme, user, _ := strings.Cut(match[:len(match)-1], "://")
	if strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https") {
		return scheme + "://***@"
	}
	if name, _, ok := strings.Cut(user, ":"); ok {
		return scheme + "://" + name + ":***@"
	}
	return match
}

func maskCredentials(text string) string {
	text = authHeader.ReplaceAllString(text, "${1}***")
	return urlCredentials.ReplaceAllStringFunc(text, maskURL)
}

// Inspect decoded arguments but replace their original spans. This also covers
// escaped or concatenated values, without changing ordinary quoting in history.
func redactHistoryEntry(line string) string {
	args, _ := scanConsoleArgs(line) // Incomplete quoted values must also be scrubbed.
	var out strings.Builder
	end := 0
	for i := 0; i < len(args); i++ {
		arg := args[i]
		raw := line[arg.start:arg.end]
		value := strings.TrimPrefix(arg.value, "-c")
		prefix := arg.value[:len(arg.value)-len(value)]
		key, _, assignment := strings.Cut(value, "=")
		secret := secretConfig.MatchString(strings.TrimSpace(key))
		switch {
		case secret && assignment:
			masked := prefix + key + "=***"
			if len(raw) >= 2 && (raw[0] == '\'' || raw[0] == '"') && raw[len(raw)-1] == raw[0] {
				masked = raw[:1] + masked + raw[:1]
			}
			out.WriteString(line[end:arg.start])
			out.WriteString(masked)
			end = arg.end
		case secret && i+1 < len(args):
			next := args[i+1]
			if strings.HasPrefix(next.value, "--") {
				continue // A config query followed by another option.
			}
			if next.value == "=" && i+2 < len(args) {
				i++
				next = args[i+1]
			}
			out.WriteString(line[end:next.start])
			out.WriteString("***")
			end = next.end
			i++
		case raw != arg.value:
			// Quotes or escapes can split the scheme from its credentials.
			masked := maskCredentials(arg.value)
			if masked == arg.value || maskCredentials(raw) != raw {
				continue
			}
			out.WriteString(line[end:arg.start])
			out.WriteString(quoteArg(masked))
			end = arg.end
		}
	}
	out.WriteString(line[end:])
	return maskCredentials(out.String())
}

// Deduplicate after masking: only the most recent copy should survive.
func redactHistory(list []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(list))
	for _, entry := range slices.Backward(list) {
		clean := redactHistoryEntry(entry)
		if !seen[clean] {
			out = append(out, clean)
			seen[clean] = true
		}
	}
	slices.Reverse(out)
	return out
}

func saveHistory(store paletteStorage, key string, list []string) {
	data, err := json.Marshal(redactHistory(list))
	if err == nil && store != nil {
		store.set(key, string(data))
	}
}

func loadHistory(store paletteStorage, key string, limit int) []string {
	var values []any
	if store == nil || json.Unmarshal([]byte(store.get(key)), &values) != nil {
		return []string{}
	}
	stored := make([]string, 0, len(values))
	for _, value := range values {
		if s, ok := value.(string); ok {
			stored = append(stored, s)
		}
	}
	clean := redactHistory(stored)
	if limit > 0 && len(clean) > limit {
		clean = clean[len(clean)-limit:]
	}
	if !slices.Equal(clean, stored) || len(stored) != len(values) {
		saveHistory(store, key, clean)
	}
	return clean
}
