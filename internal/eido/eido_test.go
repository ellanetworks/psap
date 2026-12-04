package eido

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
)

const (
	agency   = "psap.example.org"
	urn      = "urn:emergency:uid:incidentid:01M911DS97T1C5XTQKKH9GENM8:psap.example.org"
	merged   = "urn:emergency:uid:incidentid:01M911DS9E9AKYTMAF712FSSC3:psap.example.org"
	network  = "urn:emergency:uid:callid:a56e556d871:bcf.example.org"
	taker    = "taker@ellanetworks.com"
	callerNo = "+15555550100"
)

var (
	t0      = time.Date(2026, 12, 4, 17, 0, 0, 0, time.UTC)
	closed  = t0.Add(30 * time.Minute)
	located = `[{"shape":{"type":"Circle","positions":[{"latitude":45.4215,"longitude":-75.6972}],"radius":50},"method":"Cell"}]`
)

func input() Input {
	of := int64(1)

	return Input{
		AgencyID: agency, ElementID: "ella.psap.example.org",
		Incident: db.Incident{
			ID: 1, URN: urn, State: db.IncidentClosed, ClosedBy: taker, CreatedAt: t0, UpdatedAt: closed, LastAt: closed,
			ClosedAt: &closed, Type: "CARDIAC", Dispose: "handled",
			Location: &db.EmergencyLocation{
				Location: json.RawMessage(`{"civic":[{"name":"HNO","value":"12"},{"name":"RD","value":"Main St"}],` +
					`"method":"Manual","verified":true,"source":{"kind":"manual"}}`),
				SetBy: taker, SetAt: t0.Add(5 * time.Minute),
			},
		},
		Calls: []db.Call{
			{
				ID: 1, Direction: db.DirectionIn, Number: callerNo, State: db.CallEnded, Locations: located,
				AnsweredBy: taker, AnsweredAt: new(t0.Add(5 * time.Second)), CreatedAt: t0, UpdatedAt: t0.Add(time.Minute),
				EmergencyID: network, Contact: "<sip:+15555550100@10.0.0.1:5060>;+sip.instance=\"x\"",
				CallerURIs: []string{"sip:+15555550100@ims.example.org;user=phone", "tel:+15555550100"},
			},
			{
				ID: 2, Direction: db.DirectionOut, CallbackOf: &of, Number: callerNo, State: db.CallUnanswered,
				Locations: "[]", PlacedBy: taker, CreatedAt: t0.Add(2 * time.Minute), UpdatedAt: t0.Add(3 * time.Minute),
			},
		},
		Texts: []db.Text{{ID: 1, Direction: "in", Number: "15555550101", CreatedAt: t0.Add(4 * time.Minute)}},
		Notes: []db.Note{{ID: 7, Author: taker, Text: "Chest pain <b>\nconscious", CreatedAt: t0.Add(6 * time.Minute)}},
		Entries: []db.Entry{
			{Kind: db.EntryMerged, Actor: taker, Value: merged, CreatedAt: t0.Add(7 * time.Minute)},
			{Kind: db.EntryType, Actor: taker, Value: "CARDIAC", CreatedAt: t0.Add(8 * time.Minute)},
			{Kind: db.EntryClosed, Actor: taker, Value: "handled", CreatedAt: closed},
		},
		AML: []db.AMLReport{{
			ID: 3, MSISDN: "15555550100", Latitude: new(45.42), Longitude: new(-75.69), Radius: new(12), Method: "G",
			Confidence: new(68), CreatedAt: t0.Add(30 * time.Second),
		}},
	}
}

func generic(t *testing.T, e EIDO) map[string]any {
	t.Helper()

	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}

	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}

	return out
}

func components(doc map[string]any, name string) []map[string]any {
	var out []map[string]any

	switch v := doc[name].(type) {
	case []any:
		for _, c := range v {
			out = append(out, c.(map[string]any))
		}
	case map[string]any:
		out = append(out, v)
	}

	return out
}

// NENA-STA-021.1b section 2
func TestRequiredElements(t *testing.T) {
	t.Parallel()

	e, err := Build(input())
	if err != nil {
		t.Fatal(err)
	}

	doc := generic(t, e)
	prologue := []string{"$id", "lastUpdateTimeStamp", "updatedByAgencyReference"}

	for name, required := range map[string][]string{
		"":                  {"eidoVersion", "issuingElementIdentification", "agencyComponent"},
		"agencyComponent":   {"agencyRoleDescriptionRegistryText", "agencyType"},
		"agentComponent":    {"agentRoleRegistryText", "agencyReference"},
		"mergeComponent":    {"incidentMergeDirectionCode", "incidentTrackingIdentifier"},
		"incidentComponent": {"incidentTypeCommonRegistryText"},
		"callComponent":     {"callStateRegistryText", "standardPrimaryCallType", "direction", "callStartTimestamp"},
		"callbackComponent": {},
		"notesComponent":    {"notesActionComments"},
		"locationComponent": {"locationTypeDescriptionRegistryText"},
		"personComponent":   {"personIncidentRoleRegistryText"},
	} {
		list := []map[string]any{doc}
		if name != "" {
			list = components(doc, name)
		}

		if len(list) == 0 {
			t.Errorf("no %s", name)
		}

		for _, c := range list {
			for _, k := range slices.Concat(prologue, required) {
				if _, ok := c[k]; !ok {
					t.Errorf("%s %v has no %s", name, c["$id"], k)
				}
			}
		}
	}

	ids := map[string]bool{}

	for k, v := range doc {
		if list, ok := v.([]any); ok && strings.HasSuffix(k, "Component") {
			for _, c := range list {
				id := c.(map[string]any)["$id"].(string)
				if ids[id] {
					t.Errorf("$id %s is repeated", id)
				}

				ids[id] = true
			}
		}
	}

	var refs func(any)

	refs = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if r, ok := x["$ref"].(string); ok && !ids[r] && r != agency {
				t.Errorf("$ref %s points to no component", r)
			}

			for _, c := range x {
				refs(c)
			}
		case []any:
			for _, c := range x {
				refs(c)
			}
		}
	}

	ids[agency] = true

	refs(doc)
}

func TestIncidentContent(t *testing.T) {
	t.Parallel()

	e, err := Build(input())
	if err != nil {
		t.Fatal(err)
	}

	if e.ID != urn || e.Version != "1.0" || e.Issuer != "ella.psap.example.org" || e.Agencies[0].ID != agency ||
		!slices.Equal(e.Agencies[0].Types, []string{"psap"}) {
		t.Fatalf("header = %+v", e.Prologue)
	}

	agent := "taker=40ellanetworks.com@" + agency
	if len(e.Agents) != 1 || e.Agents[0].ID != agent || e.Agents[0].Roles[0] != "Call Taking" {
		t.Fatalf("agents = %+v", e.Agents)
	}

	if len(e.Merges) != 1 || e.Merges[0].Incident != merged || e.Merges[0].Direction != "REPLACED" {
		t.Fatalf("merges = %+v", e.Merges)
	}

	inc := e.Incident
	if inc == nil || inc.Type != "CARDIAC" || inc.Status[0] != "Closed" || len(inc.Dispositions) != 1 ||
		inc.Dispositions[0].Common != "05" || inc.Dispositions[0].Category != "handled" || len(inc.Locations) != 1 ||
		len(inc.Notes) != 1 {
		t.Fatalf("incident = %+v", inc)
	}

	if len(e.Calls) != 2 {
		t.Fatalf("calls = %+v", e.Calls)
	}

	in, out := e.Calls[0], e.Calls[1]
	if in.ID != network || in.Direction != "incoming" || in.State != "callEnd" || in.Answered == nil ||
		in.Callback == nil || len(in.Locations) != 1 || !slices.Equal(in.Related, []string{out.ID}) {
		t.Fatalf("incoming call = %+v", in)
	}

	if !emergency.ValidCallURN(out.ID) || out.Direction != "outgoing" || !slices.Equal(out.Related, []string{network}) ||
		out.Callback != nil || len(out.Persons) != 1 {
		t.Fatalf("callback = %+v", out)
	}

	if len(e.Persons) != 2 || len(e.Callbacks) != 2 ||
		!slices.Equal(e.Callbacks[0].URIs, []string{"sip:+15555550100@ims.example.org;user=phone", "tel:+15555550100"}) ||
		e.Callbacks[0].Contact != "sip:+15555550100@10.0.0.1:5060" || e.Callbacks[1].URIs[0] != "tel:+15555550101" ||
		len(e.Persons[0].Calls) != 2 || len(e.Persons[0].Locations) != 1 {
		t.Fatalf("persons = %+v, callbacks = %+v", e.Persons, e.Callbacks)
	}

	if e.Notes[0].Comments != "Chest pain &lt;b&gt;<br>conscious" || e.Notes[0].Agent.Ref != agent {
		t.Fatalf("note = %+v", e.Notes[0])
	}

	kinds := map[string]int{}
	for _, l := range e.Locations {
		kinds[l.Type]++

		parsed, _, err := emergency.ParsePIDFLO([]byte(l.ByValue))
		if err != nil || len(parsed) != 1 {
			t.Fatalf("location %s = %v, %v", l.ID, parsed, err)
		}
	}

	if kinds["CurrentIncident"] != 1 || kinds["Caller"] != 2 || e.Locations[0].Description == "" {
		t.Fatalf("locations = %+v", e.Locations)
	}
}

func TestNoIncidentComponentWithoutAType(t *testing.T) {
	t.Parallel()

	in := input()
	in.Incident.Type = ""

	e, err := Build(in)
	if err != nil || e.Incident != nil {
		t.Fatalf("EIDO = %+v, %v, want no incident component", e.Incident, err)
	}
}

func TestMergedIncidentPointsToTheKeptOne(t *testing.T) {
	t.Parallel()

	in := input()
	in.Incident.URN, in.Incident.State, in.Incident.MergedURN = merged, db.IncidentMerged, urn
	in.Entries, in.Calls, in.Notes, in.AML = nil, nil, nil, nil

	e, err := Build(in)
	if err != nil || len(e.Merges) != 1 || e.Merges[0].Incident != urn || e.Merges[0].Direction != "REPLACING" {
		t.Fatalf("merges = %+v, %v", e.Merges, err)
	}
}

func TestIdentifiersDifferAcrossIncidents(t *testing.T) {
	t.Parallel()

	first, err := Build(input())
	if err != nil {
		t.Fatal(err)
	}

	other := input()
	other.Incident.URN = merged

	second, err := Build(other)
	if err != nil {
		t.Fatal(err)
	}

	ids := map[string]bool{}

	for _, e := range []EIDO{first, second} {
		for _, id := range []string{
			e.Incident.ID, e.Incident.Dispositions[0].ID, e.Locations[0].ID, e.Persons[0].ID,
			e.Callbacks[0].ID, e.Notes[0].ID,
		} {
			if ids[id] {
				t.Fatalf("$id %s is in two incidents", id)
			}

			ids[id] = true
		}
	}
}

// NENA-STA-010.3f section 2.1.2
func TestAgentIdentifiers(t *testing.T) {
	t.Parallel()

	b := &builder{in: Input{AgencyID: agency}, agents: map[string]bool{}}

	for email, want := range map[string]string{
		"bob@psap.example.org":  "bob@psap.example.org",
		"Bob@a.com":             "bob=40a.com@psap.example.org",
		"bob@b.com":             "bob=40b.com@psap.example.org",
		"jo+x@a.com":            "jo=2Bx=40a.com@psap.example.org",
		"jo=2Bx@a.com":          "jo=3D2bx=40a.com@psap.example.org",
		"a..b@psap.example.org": "a=2E=2Eb@psap.example.org",
	} {
		if got := b.agent(email); got != want {
			t.Errorf("agent(%q) = %q, want %q", email, got, want)
		}
	}
}

// NENA-STA-021.1b section 2.16
func TestEveryCallHasAPerson(t *testing.T) {
	t.Parallel()

	in := input()
	in.Calls = []db.Call{{
		ID: 9, Direction: db.DirectionIn, Number: "", State: db.CallEnded, Locations: "[]", CreatedAt: t0,
		UpdatedAt: t0,
	}}
	in.Texts, in.AML = nil, nil

	e, err := Build(in)
	if err != nil || len(e.Calls) != 1 || len(e.Calls[0].Persons) != 1 || len(e.Persons) != 1 || e.Calls[0].Callback != nil {
		t.Fatalf("call = %+v, persons = %+v, %v", e.Calls, e.Persons, err)
	}
}
