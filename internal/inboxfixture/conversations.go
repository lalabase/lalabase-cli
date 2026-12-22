package inboxfixture

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The person's conversations over REST (N1), in the shape the core sends
// them, the newest post first. Nordlicht has 28 (two pages of 25): the four
// the contract records (#1 with two unread messages, #2 where the person is
// alone, #3 without a title, its last message their own, #4 whose last
// writer is gone), #5 with a title and a person that try to reach the
// terminal, #6 whose last message is two files without a word, and 22 plain
// ones made from #1. Südwind has none. An organisation the token does not
// reach answers 404. A fixture before R1 lists no such capability and has no
// route here.

const (
	// ConversationCount and UnreadConversations are Nordlicht's.
	ConversationCount   = 28
	UnreadConversations = 4

	// HostileConversationTitle and HostilePersonName are those of
	// conversation #5: a colour, a title change, a copy to the clipboard and
	// a right-to-left override.
	HostileConversationTitle = "Plan \x1b[31mred\x1b[0m \x1b]0;owned\x07\u202eevil"
	HostilePersonName        = "Mallory\x1b]52;c;cGF3bmVk\x07 \u202eMoe"
)

// recordedConversations are the rows of the recorded list.
func recordedConversations(file contractFile) ([]map[string]any, error) {
	var list struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(file.Contract.REST["GET /api/v1/conversations"]["ok"].Response.Body, &list); err != nil || len(list.Data) != 4 {
		return nil, errors.New("inbox fixture: the contract copy does not record the four conversations")
	}
	return list.Data, nil
}

// ConversationID is the id of conversation n of the list, from 1.
func ConversationID(n int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", 120+n)
}

// conversationNumber is the n of a ConversationID.
func conversationNumber(id string) int {
	n, _ := strconv.Atoi(id[strings.LastIndex(id, "-")+1:])
	return n - 120
}

// conversationRows makes the list from the recorded rows.
func conversationRows(recorded []map[string]any) []map[string]any {
	rows := slices.Clone(recorded)
	for n := len(rows) + 1; n <= ConversationCount; n++ {
		row := maps.Clone(recorded[0])
		row["id"], row["title"], row["unread"] = ConversationID(n), fmt.Sprintf("Conversation %d", n), 0
		row["last_post_at"] = time.Date(2025, 12, 34-n, 9, 0, 0, 0, time.UTC).Format(time.RFC3339)
		last := maps.Clone(recorded[0]["last_message"].(map[string]any))
		last["text"] = fmt.Sprintf("The last word of conversation %d.", n)
		switch n {
		case 5:
			mallory := map[string]any{"id": "00000000-0000-4000-8000-000000000013", "name": HostilePersonName, "picture": nil}
			row["title"], row["unread"] = HostileConversationTitle, 1
			row["people"] = []any{recorded[2]["people"].([]any)[0], mallory}
			last["author"], last["text"] = mallory, "Read \x1b[2Jthis\u202e now"
		case 6:
			last["text"], last["files_count"] = nil, 2
		}
		row["last_message"] = last
		rows = append(rows, row)
	}
	return rows
}

// restConversations is GET /api/v1/conversations: the paging checked before
// the organisation, as the core does; a page past the end is the last one.
func (f *Fixture) restConversations(w http.ResponseWriter, r *http.Request, req Request) {
	q := r.URL.Query()
	f.mu.Lock()
	conversations := slices.Clone(f.conversations)
	f.mu.Unlock()
	page, perPage := 1, 25
	for name, v := range map[string]*int{"page": &page, "per_page": &perPage} {
		if raw := q.Get(name); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || name == "per_page" && n > 100 {
				restError(w, req, f, http.StatusBadRequest, "invalid_input", "invalid "+name)
				return
			}
			*v = n
		}
	}
	var rows []map[string]any
	counts := []map[string]any{}
	unread := 0
	wanted := q["organisation_ids[]"]
	for _, org := range f.orgs {
		if len(wanted) > 0 && !slices.Contains(wanted, org["id"].(string)) {
			continue
		}
		n := 0
		for _, row := range conversations {
			if row["organisation"].(map[string]any)["id"] == org["id"] {
				rows = append(rows, row)
				if fmt.Sprint(row["unread"]) != "0" {
					n++
				}
			}
		}
		unread += n
		counts = append(counts, map[string]any{"id": org["id"], "name": org["name"], "unread_conversations": n})
	}
	if len(counts) < len(wanted) {
		restError(w, req, f, http.StatusNotFound, "not_found", "")
		return
	}
	page = min(page, max(1, (len(rows)+perPage-1)/perPage))
	from := (page - 1) * perPage
	restObject(w, req, f, map[string]any{
		"data": append([]map[string]any{}, rows[from:min(len(rows), from+perPage)]...),
		"meta": map[string]any{"page": page, "per_page": perPage, "total": len(rows), "unread_conversations": unread, "by_organisation": counts},
	})
}
