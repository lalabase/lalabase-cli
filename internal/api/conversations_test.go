package api

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/lalabase/lalabase-cli/internal/transport"
)

// N1: the conversations of a person over REST (API 1.18). Every answer is
// a recorded one of the contract.

const conversationsGroup = "GET /api/v1/conversations"

func TestTheConversationListSendsTheQueryAndReadsTheRecordedPage(t *testing.T) {
	ctx := context.Background()
	api, sent := restRecorded(t, conversationsGroup, "ok_organisation")
	ans := api.ConversationsRESTAnswer(ctx, ConversationQuery{OrganisationID: org, Page: 2, PerPage: 25})
	if !ans.OK() {
		t.Fatalf("%v %s", ans.Class, ans.Message)
	}
	// organisation_ids[], a list of one, as the server demands it.
	sentOnce(t, *sent, "/api/v1/conversations?organisation_ids%5B%5D="+org+"&page=2&per_page=25")
	page, decoded := DecodeConversationsREST(ans)
	if !decoded.OK() || len(page.Data) != 4 || page.Meta.Total != 4 || page.Meta.Unread != 3 || CheckConversationPage(page) != nil {
		t.Fatalf("%v %+v", decoded.Class, page)
	}
	if len(page.Meta.ByOrganisation) != 1 || page.Meta.ByOrganisation[0].ID != org || page.Meta.ByOrganisation[0].Unread != 3 {
		t.Fatalf("counts %+v", page.Meta.ByOrganisation)
	}
	offer, untitled, round := page.Data[0], page.Data[2], page.Data[3]
	if offer.Title == nil || *offer.Title != "Angebot Relaunch" || offer.Unread != 2 || offer.Organisation.Name != "Nordlicht GmbH" ||
		len(offer.People) != 2 || offer.People[0].Name != "Ben Berger" || offer.LastPostAt != "2026-01-02T09:03:00Z" ||
		offer.LastMessage == nil || *offer.LastMessage.Text != "Passt dir Donnerstag für die Durchsicht?" || offer.LastMessage.Author.Name != "Ben Berger" || offer.LastMessage.Own {
		t.Fatalf("the offer: %+v", offer)
	}
	// A conversation without a title, its last message the person's own; one
	// whose last writer's account was erased.
	if untitled.Title != nil || !untitled.LastMessage.Own || round.LastMessage.Author != nil {
		t.Fatalf("untitled %+v, round %+v", untitled, round)
	}
	if string(decoded.Payload) != string(ans.Payload) {
		t.Fatal("the list's payload changed")
	}
	// Without an organisation and a page nothing of either is sent.
	api, sent = restRecorded(t, conversationsGroup, "ok")
	api.ConversationsRESTAnswer(ctx, ConversationQuery{})
	sentOnce(t, *sent, "/api/v1/conversations")
}

func TestEveryRecordedConversationListReads(t *testing.T) {
	ctx := context.Background()
	for name, want := range map[string]struct{ rows, total, unread int }{
		"ok": {4, 4, 3}, "ok_organisation": {4, 4, 3}, "ok_page": {2, 4, 3}, "empty": {0, 0, 0}, "empty_reach": {0, 0, 0},
	} {
		api, _ := restRecorded(t, conversationsGroup, name)
		page, ans := DecodeConversationsREST(api.ConversationsRESTAnswer(ctx, ConversationQuery{}))
		if !ans.OK() || page.Data == nil || len(page.Data) != want.rows || page.Meta.Total != want.total || page.Meta.Unread != want.unread {
			t.Errorf("%s: %v %q %+v", name, ans.Class, ans.Message, page)
			continue
		}
		if err := CheckConversationPage(page); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, class := range map[string]transport.Class{
		"invalid_input_organisation_ids": transport.InvalidInput, "invalid_input_per_page": transport.InvalidInput,
		"not_found_organisation": transport.NotFound, "unauthorized": transport.Unauthenticated,
	} {
		api, _ := restRecorded(t, conversationsGroup, name)
		page, ans := DecodeConversationsREST(api.ConversationsRESTAnswer(ctx, ConversationQuery{}))
		if ans.Class != class || len(page.Data) != 0 {
			t.Errorf("%s: %v %+v", name, ans.Class, page)
		}
	}
}

// What may be null is read as such, and a server before API 1.29 names no
// count of files; anything else missing fails the answer.
func TestAConversationListIsReadLenientlyWhereItMayBeNullAndNowhereElse(t *testing.T) {
	read := func(change func(row, meta map[string]any)) (ConversationPage, transport.Answer) {
		var body map[string]any
		if err := json.Unmarshal(recordedREST(t, conversationsGroup, "ok"), &body); err != nil {
			t.Fatal(err)
		}
		change(firstRow(body), body["meta"].(map[string]any))
		payload, _ := json.Marshal(body)
		return DecodeConversationsREST(transport.Answer{Class: transport.Object, Payload: payload, Status: 200, Sent: true})
	}
	message := func(row map[string]any) map[string]any { return row["last_message"].(map[string]any) }
	for name, change := range map[string]func(row, meta map[string]any){
		"no last message":        func(r, _ map[string]any) { r["last_message"] = nil },
		"a message of files":     func(r, _ map[string]any) { message(r)["text"] = nil },
		"no count of files":      func(r, _ map[string]any) { delete(message(r), "files_count") },
		"a person without name":  func(r, _ map[string]any) { r["people"].([]any)[0].(map[string]any)["name"] = nil },
		"nobody":                 func(r, _ map[string]any) { r["people"] = []any{} },
		"an author without name": func(r, _ map[string]any) { message(r)["author"].(map[string]any)["name"] = nil },
	} {
		if page, ans := read(change); !ans.OK() || len(page.Data) != 4 {
			t.Errorf("%s: %v %q", name, ans.Class, ans.Message)
		}
	}
	for field, change := range map[string]func(row, meta map[string]any){
		"data[0].organisation.id":   func(r, _ map[string]any) { delete(r["organisation"].(map[string]any), "id") },
		"data[0].people[1].id":      func(r, _ map[string]any) { delete(r["people"].([]any)[1].(map[string]any), "id") },
		"data[0].last_post_at":      func(r, _ map[string]any) { r["last_post_at"] = nil },
		"data[0].last_message.own":  func(r, _ map[string]any) { delete(message(r), "own") },
		"data[0].title":             func(r, _ map[string]any) { delete(r, "title") },
		"data[0].last_message.text": func(r, _ map[string]any) { delete(message(r), "text") },
		"files_count":               func(r, _ map[string]any) { message(r)["files_count"] = nil },
		"by_organisation[0].name":   func(_, m map[string]any) { delete(m["by_organisation"].([]any)[0].(map[string]any), "name") },
		"data[0].unread":            func(r, _ map[string]any) { delete(r, "unread") },
		"meta.unread_conversations": func(_, m map[string]any) { m["unread_conversations"] = nil },
		"meta.by_organisation[]":    func(_, m map[string]any) { m["by_organisation"] = nil },
	} {
		if _, ans := read(change); ans.Class != transport.Protocol || !strings.Contains(ans.Message, field) {
			t.Errorf("%s: %v %q", field, ans.Class, ans.Message)
		}
	}
}

// What the spec cannot say: a page within its own counts, ids that come
// once, no count below zero.
func TestAConversationPageAgainstItsOwnCounts(t *testing.T) {
	row := func(id string) ConversationRow { return ConversationRow{ConversationHead: ConversationHead{ID: id}} }
	good := ConversationPage{Data: []ConversationRow{row("a"), row("b")}}
	good.Meta.Page, good.Meta.PerPage, good.Meta.Total = 1, 2, 2
	good.Meta.ByOrganisation = []ConversationCount{{Ref: Ref{ID: "o"}}}
	if err := CheckConversationPage(good); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(p *ConversationPage){
		"page 0":             func(p *ConversationPage) { p.Meta.Page = 0 },
		"per page 0":         func(p *ConversationPage) { p.Meta.PerPage = 0 },
		"negative total":     func(p *ConversationPage) { p.Meta.Total = -1 },
		"negative unread":    func(p *ConversationPage) { p.Meta.Unread = -1 },
		"over per page":      func(p *ConversationPage) { p.Meta.PerPage = 1 },
		"over the total":     func(p *ConversationPage) { p.Meta.Total = 1 },
		"an id twice":        func(p *ConversationPage) { p.Data[1].ID = "a" },
		"an empty id":        func(p *ConversationPage) { p.Data[1].ID = "" },
		"a row below zero":   func(p *ConversationPage) { p.Data[1].Unread = -1 },
		"a count below zero": func(p *ConversationPage) { p.Meta.ByOrganisation[0].Unread = -1 },
		"files below zero":   func(p *ConversationPage) { p.Data[0].LastMessage = &LastMessage{FilesCount: -1} },
		"an organisation twice": func(p *ConversationPage) {
			p.Meta.ByOrganisation = append(p.Meta.ByOrganisation, p.Meta.ByOrganisation[0])
		},
	} {
		p := good
		p.Data, p.Meta.ByOrganisation = slices.Clone(good.Data), slices.Clone(good.Meta.ByOrganisation)
		change(&p)
		if err := CheckConversationPage(p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
