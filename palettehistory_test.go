package main

import (
	"encoding/json"
	"strings"
	"testing"
)

const historyKey = "adar.console.history"

// historyMemory isolates persistence and counts writes.
type historyMemory struct {
	value  string
	writes int
}

// get reads the test history key.
func (m *historyMemory) get(key string) string {
	if key != historyKey {
		return ""
	}
	return m.value
}

// set records writes to the test history key.
func (m *historyMemory) set(key, value string) {
	m.writes++
	if key == historyKey {
		m.value = value
	}
}

// TestRedactHistoryEntry covers redactHistoryEntry.
func TestRedactHistoryEntry(t *testing.T) {
	t.Run("hides credentials embedded in http(s) URLs (user:token or a bare token user)", func(t *testing.T) {
		eq(t, "redaction", redactHistoryEntry("remote set-url origin https://me:ghp_abc123@github.com/me/repo.git"), "remote set-url origin https://***@github.com/me/repo.git")
		eq(t, "redaction", redactHistoryEntry("clone https://oauth2:glpat-XYZ@gitlab.com/g/r.git dir"), "clone https://***@gitlab.com/g/r.git dir")
		eq(t, "redaction", redactHistoryEntry("clone \"https://ghp_tok@github.com/o/r\""), "clone \"https://***@github.com/o/r\"")
	})
	t.Run("hides passwords in other URL schemes but keeps a plain ssh user", func(t *testing.T) {
		eq(t, "redaction", redactHistoryEntry("remote add x ssh://git:hunter2@host/r.git"), "remote add x ssh://git:***@host/r.git")
		eq(t, "redaction", redactHistoryEntry("remote add x ssh://git@github.com/o/r.git"), "remote add x ssh://git@github.com/o/r.git")
		eq(t, "redaction", redactHistoryEntry("remote add x git@github.com:o/r.git"), "remote add x git@github.com:o/r.git")
	})
	t.Run("hides extraHeader / credential config values in every quoting style", func(t *testing.T) {
		eq(t, "redaction", redactHistoryEntry("-c http.extraHeader=\"Authorization: Bearer SECRET\" fetch"), "-c http.extraHeader=*** fetch")
		eq(t, "redaction", redactHistoryEntry("-c 'http.extraheader=Authorization: Basic SECRET' fetch origin"), "-c 'http.extraheader=***' fetch origin")
		eq(t, "redaction", redactHistoryEntry("-c \"http.https://example.com/.extraHeader=PRIVATE-TOKEN: SECRET\" pull"), "-c \"http.https://example.com/.extraHeader=***\" pull")
		eq(t, "redaction", redactHistoryEntry("config --global http.https://github.com/.extraheader \"AUTHORIZATION: basic SECRET\""), "config --global http.https://github.com/.extraheader ***")
		eq(t, "redaction", redactHistoryEntry("config --unset credential.helper"), "config --unset credential.helper")
		eq(t, "redaction", redactHistoryEntry("config --get-all http.extraheader --show-origin"), "config --get-all http.extraheader --show-origin")
		eq(t, "redaction", redactHistoryEntry("-c credential.helper='!f() { echo password=SECRET; }; f' push"), "-c credential.helper=*** push")
		eq(t, "redaction", redactHistoryEntry("-c http.extraHeader=Authorization:SECRET fetch"), "-c http.extraHeader=*** fetch")
	})
	t.Run("leaves ordinary commands alone", func(t *testing.T) {
		for _, line := range []string{"status", "log --oneline -20", "commit -m \"fix: a=b\"", "fetch https://github.com/o/r.git", "config user.email a@b.c"} {
			eq(t, "ordinary", redactHistoryEntry(line), line)
		}
	})
}

// TestPersistedConsoleHistory covers persisted console history.
func TestPersistedConsoleHistory(t *testing.T) {
	t.Run("stores only redacted entries; the in-memory list keeps the raw line", func(t *testing.T) {
		store := &historyMemory{}
		raw := "remote set-url origin https://me:ghp_SECRET@github.com/me/repo.git"
		mem := pushHistory([]string{"status"}, raw, 100)
		saveHistory(store, historyKey, mem)
		if len(mem) == 0 || mem[len(mem)-1] != raw {
			t.Error("raw command not kept in memory")
		}
		eq(t, "secret persisted", strings.Contains(store.value, "ghp_SECRET"), false)
		var got []string
		if err := json.Unmarshal([]byte(store.value), &got); err != nil {
			t.Fatal(err)
		}
		eq(t, "stored", got, []string{"status", "remote set-url origin https://***@github.com/me/repo.git"})
	})
	t.Run("scrubs tokens stored by earlier versions when loading", func(t *testing.T) {
		store := &historyMemory{value: `["status","clone https://oauth2:glpat-OLD@gitlab.com/g/r.git","-c http.extraHeader=\"Authorization: Bearer OLD\" fetch"]`}
		eq(t, "loaded", loadHistory(store, historyKey, 100), []string{"status", "clone https://***@gitlab.com/g/r.git", "-c http.extraHeader=*** fetch"})
		eq(t, "old token", strings.Contains(store.value, "OLD"), false)
	})
	t.Run("does not rewrite clean storage and keeps the latest of entries that redact to the same text", func(t *testing.T) {
		eq(t, "deduplication", redactHistory([]string{"push https://a:t1@h/r", "status", "push https://a:t2@h/r"}), []string{"status", "push https://***@h/r"})
		store := &historyMemory{value: `["status"]`}
		eq(t, "loaded", loadHistory(store, historyKey, 100), []string{"status"})
		eq(t, "writes", store.writes, 0)
	})
}
