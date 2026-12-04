package eido

import (
	"encoding/json"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
)

const (
	Version     = "1.0"
	MediaType   = "application/emergency.eido+json"
	componentNS = "urn:emergency:uid:eidodatacomponent:"

	roleCallReceiving = "CallReceiving"
	agencyPSAP        = "psap"
	agentCallTaking   = "Call Taking"
	personCaller      = "Caller"
	callEmergency     = "emergency"
	locationCaller    = "Caller"
	locationIncident  = "CurrentIncident"
	statusActive      = "Active"
	statusClosed      = "Closed"
	mergeReplaced     = "REPLACED"
	mergeReplacing    = "REPLACING"

	stateAlerting = "callAlerting"
	stateAnswered = "callAnswered"
	stateEnd      = "callEnd"
)

type Ref struct {
	Ref string `json:"$ref"`
}

type Prologue struct {
	ID            string    `json:"$id"`
	LastUpdate    time.Time `json:"lastUpdateTimeStamp"`
	UpdatedAgency Ref       `json:"updatedByAgencyReference"`
	UpdatedAgent  *Ref      `json:"updatedByAgentReference,omitempty"`
}

type Agency struct {
	Prologue
	Roles []string `json:"agencyRoleDescriptionRegistryText"`
	Types []string `json:"agencyType"`
}

type Agent struct {
	Prologue
	Roles  []string `json:"agentRoleRegistryText"`
	Agency Ref      `json:"agencyReference"`
}

type Merge struct {
	Prologue
	Incident  string `json:"incidentTrackingIdentifier"`
	Direction string `json:"incidentMergeDirectionCode"`
}

type Disposition struct {
	Prologue
	Common      string `json:"dispositionCommonRegistryCode"`
	Primary     bool   `json:"dispositionPrimaryIndicator"`
	Category    string `json:"dispositionCategoryText,omitempty"`
	Description string `json:"dispositionDescriptionText,omitempty"`
}

type Incident struct {
	Prologue
	Type         string        `json:"incidentTypeCommonRegistryText"`
	Status       []string      `json:"incidentStatusCommonRegistryText,omitempty"`
	Agents       []Ref         `json:"agentReference,omitempty"`
	Locations    []Ref         `json:"locationReference,omitempty"`
	Dispositions []Disposition `json:"dispositionComponent,omitempty"`
	Notes        []Ref         `json:"notesReference,omitempty"`
}

type Call struct {
	Prologue
	Related   []string   `json:"relatedCallIdentifier,omitempty"`
	Primary   string     `json:"standardPrimaryCallType"`
	Direction string     `json:"direction"`
	Start     time.Time  `json:"callStartTimestamp"`
	Answered  *time.Time `json:"answerDate,omitempty"`
	State     string     `json:"callStateRegistryText"`
	Callback  *Ref       `json:"callBackReference,omitempty"`
	Agents    []Ref      `json:"agentReference,omitempty"`
	Locations []Ref      `json:"locationReference,omitempty"`
	Persons   []Ref      `json:"personReference,omitempty"`
}

type Callback struct {
	Prologue
	URIs    []string `json:"callBackInformationUri,omitempty"`
	Contact string   `json:"deviceContactHeader,omitempty"`
}

type Person struct {
	Prologue
	Roles     []string `json:"personIncidentRoleRegistryText"`
	Calls     []string `json:"callIdentifier,omitempty"`
	Locations []Ref    `json:"locationReference,omitempty"`
	Callback  *Ref     `json:"callBackReference,omitempty"`
}

type Location struct {
	Prologue
	Type        string `json:"locationTypeDescriptionRegistryText"`
	ByValue     string `json:"locationByValue"`
	Description string `json:"locationDescriptionText,omitempty"`
}

type Note struct {
	Prologue
	Comments string `json:"notesActionComments"`
	Agent    *Ref   `json:"agentReference,omitempty"`
}

type EIDO struct {
	Prologue
	Version   string     `json:"eidoVersion"`
	Issuer    string     `json:"issuingElementIdentification"`
	Merges    []Merge    `json:"mergeComponent,omitempty"`
	Incident  *Incident  `json:"incidentComponent,omitempty"`
	Calls     []Call     `json:"callComponent,omitempty"`
	Callbacks []Callback `json:"callbackComponent,omitempty"`
	Agencies  []Agency   `json:"agencyComponent"`
	Agents    []Agent    `json:"agentComponent,omitempty"`
	Notes     []Note     `json:"notesComponent,omitempty"`
	Locations []Location `json:"locationComponent,omitempty"`
	Persons   []Person   `json:"personComponent,omitempty"`
}

type Input struct {
	AgencyID  string
	ElementID string
	Incident  db.Incident
	Calls     []db.Call
	Texts     []db.Text
	Notes     []db.Note
	Entries   []db.Entry
	AML       []db.AMLReport
}

type builder struct {
	in      Input
	eido    EIDO
	agents  map[string]bool
	persons map[string]int
}

type emergencyLocation struct {
	Shape    *emergency.Shape         `json:"shape"`
	Civic    []emergency.CivicElement `json:"civic"`
	Method   string                   `json:"method"`
	Verified bool                     `json:"verified"`
}

var amlMethods = map[string]string{"G": "GPS", "W": "802.11", "C": "Cell"}

// NENA-STA-021.1b section 2
// NENA-STA-021.1b section 2.4
func Build(in Input) (EIDO, error) {
	b := &builder{in: in, agents: map[string]bool{}, persons: map[string]int{}}
	i := in.Incident

	b.eido = EIDO{
		Prologue: b.prologue(i.URN, i.LastAt, ""), Version: Version, Issuer: in.ElementID,
		Agencies: []Agency{{
			Prologue: b.prologue(in.AgencyID, i.CreatedAt, ""), Roles: []string{roleCallReceiving}, Types: []string{agencyPSAP},
		}},
	}

	b.merges()

	incidentLocation, err := b.emergencyLocation()
	if err != nil {
		return EIDO{}, err
	}

	if err := b.calls(); err != nil {
		return EIDO{}, err
	}

	b.texts()

	if err := b.aml(); err != nil {
		return EIDO{}, err
	}

	notes := b.notes()
	b.incident(incidentLocation, notes)
	b.agentComponents()

	return b.eido, nil
}

func (b *builder) id(kind string) string {
	return componentNS + kind + ":" + b.in.AgencyID
}

func (b *builder) prologue(id string, at time.Time, by string) Prologue {
	p := Prologue{ID: id, LastUpdate: at.UTC(), UpdatedAgency: Ref{b.in.AgencyID}}
	if agent := b.agent(by); agent != "" {
		p.UpdatedAgent = &Ref{agent}
	}

	return p
}

// NENA-STA-010.3f section 2.1.2
func (b *builder) agent(email string) string {
	if email == "" {
		return ""
	}

	user, _, _ := strings.Cut(email, "@")
	user = strings.Map(func(r rune) rune {
		if r < 0x80 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("!#$%&'*+-/=?^_`{|}~.", r)) {
			return r
		}

		return '_'
	}, user)
	user = strings.Trim(user, ".")

	if user == "" {
		user = "_"
	}

	id := user + "@" + b.in.AgencyID
	b.agents[id] = true

	return id
}

func (b *builder) agentRefs(emails ...string) []Ref {
	var out []Ref

	for _, e := range emails {
		if a := b.agent(e); a != "" && !slices.Contains(out, Ref{a}) {
			out = append(out, Ref{a})
		}
	}

	return out
}

// NENA-STA-021.1b section 2.5
func (b *builder) agentComponents() {
	ids := make([]string, 0, len(b.agents))
	for id := range b.agents {
		ids = append(ids, id)
	}

	slices.Sort(ids)

	for _, id := range ids {
		b.eido.Agents = append(b.eido.Agents, Agent{
			Prologue: Prologue{ID: id, LastUpdate: b.in.Incident.CreatedAt.UTC(), UpdatedAgency: Ref{b.in.AgencyID}},
			Roles:    []string{agentCallTaking}, Agency: Ref{b.in.AgencyID},
		})
	}
}

// NENA-STA-021.1b section 2.7
func (b *builder) merges() {
	i := b.in.Incident

	for n, e := range b.in.Entries {
		if e.Kind == db.EntryMerged {
			b.eido.Merges = append(b.eido.Merges, Merge{
				Prologue: b.prologue(b.id("merge"+strconv.Itoa(n)), e.CreatedAt, e.Actor), Incident: e.Value,
				Direction: mergeReplaced,
			})
		}
	}

	if i.State == db.IncidentMerged && i.MergedURN != "" && i.ClosedAt != nil {
		b.eido.Merges = append(b.eido.Merges, Merge{
			Prologue: b.prologue(b.id("mergedinto"), *i.ClosedAt, i.ClosedBy), Incident: i.MergedURN,
			Direction: mergeReplacing,
		})
	}
}

// NENA-STA-021.1b section 2.18
func (b *builder) location(id, kind string, at time.Time, by string, l emergency.Location) (Ref, error) {
	pidf, err := emergency.EncodePIDFLO(l, "pres:"+uniquePart(b.in.Incident.URN)+"@"+b.in.AgencyID)
	if err != nil {
		return Ref{}, fmt.Errorf("location %s: %w", id, err)
	}

	b.eido.Locations = append(b.eido.Locations, Location{Prologue: b.prologue(id, at, by), Type: kind, ByValue: pidf})

	return Ref{id}, nil
}

func uniquePart(urn string) string {
	rest := strings.TrimPrefix(strings.ToLower(urn), strings.ToLower(emergency.IncidentPrefix))
	unique, _, _ := strings.Cut(rest, ":")

	return unique
}

func (b *builder) emergencyLocation() (*Ref, error) {
	set := b.in.Incident.Location
	if set == nil {
		return nil, nil
	}

	var l emergencyLocation
	if err := json.Unmarshal(set.Location, &l); err != nil {
		return nil, fmt.Errorf("emergency location: %w", err)
	}

	ref, err := b.location(b.id("emergencylocation"), locationIncident, set.SetAt, set.SetBy,
		emergency.Location{Shape: l.Shape, Civic: l.Civic, Method: l.Method})
	if err != nil {
		return nil, err
	}

	if l.Verified {
		b.eido.Locations[len(b.eido.Locations)-1].Description = "Verified by the call taker"
	}

	return &ref, nil
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}

		return r
	}, s)
}

func (b *builder) callID(c db.Call) string {
	if c.EmergencyID != "" {
		return c.EmergencyID
	}

	return emergency.LocalCallURN(b.in.ElementID, c.CreatedAt, c.ID)
}

// NENA-STA-021.1b section 2.11
// NENA-STA-021.1b section 2.16
func (b *builder) person(number string, at time.Time, contact string) (Ref, Ref, bool) {
	n := digits(number)
	if n == "" {
		return Ref{}, Ref{}, false
	}

	person, callback := Ref{b.id("person" + n)}, Ref{b.id("callback" + n)}

	if k, ok := b.persons[n]; ok {
		cb := &b.eido.Callbacks[k]
		if contact != "" {
			cb.Contact = contact
		}

		cb.LastUpdate = maxTime(cb.LastUpdate, at.UTC())
		b.eido.Persons[k].LastUpdate = maxTime(b.eido.Persons[k].LastUpdate, at.UTC())

		return person, callback, true
	}

	b.persons[n] = len(b.eido.Persons)
	b.eido.Callbacks = append(b.eido.Callbacks, Callback{
		Prologue: b.prologue(callback.Ref, at, ""), URIs: []string{"tel:+" + n}, Contact: contact,
	})
	b.eido.Persons = append(b.eido.Persons, Person{
		Prologue: b.prologue(person.Ref, at, ""), Roles: []string{personCaller}, Callback: &callback,
	})

	return person, callback, true
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}

	return a
}

func contactURI(h string) string {
	if start := strings.IndexByte(h, '<'); start >= 0 {
		if end := strings.IndexByte(h[start:], '>'); end > 0 {
			return h[start+1 : start+end]
		}
	}

	return strings.TrimSpace(h)
}

// NENA-STA-010.3f section 10.24
func callState(c db.Call) string {
	switch c.State {
	case db.CallRinging, db.CallCalling:
		return stateAlerting
	case db.CallAnswered:
		return stateAnswered
	}

	return stateEnd
}

// NENA-STA-021.1b section 2.10
func (b *builder) calls() error {
	related := map[int64][]string{}

	for _, c := range b.in.Calls {
		if c.CallbackOf != nil {
			related[*c.CallbackOf] = append(related[*c.CallbackOf], b.callID(c))
		}
	}

	byID := map[int64]db.Call{}
	for _, c := range b.in.Calls {
		byID[c.ID] = c
	}

	for _, c := range b.in.Calls {
		id := b.callID(c)
		by := c.AnsweredBy

		direction := "incoming"
		if c.Direction == db.DirectionOut {
			direction, by = "outgoing", c.PlacedBy
		}

		call := Call{
			Prologue: b.prologue(id, c.UpdatedAt, by), Related: related[c.ID], Primary: callEmergency,
			Direction: direction, Start: c.CreatedAt.UTC(), State: callState(c), Agents: b.agentRefs(by),
		}

		if c.AnsweredAt != nil {
			call.Answered = new(c.AnsweredAt.UTC())
		}

		if c.CallbackOf != nil {
			if of, ok := byID[*c.CallbackOf]; ok {
				call.Related = append(call.Related, b.callID(of))
			}
		}

		contact := ""
		if c.Direction == db.DirectionIn {
			contact = contactURI(c.Contact)
		}

		if person, callback, ok := b.person(c.Number, c.UpdatedAt, contact); ok {
			call.Persons = []Ref{person}
			p := &b.eido.Persons[b.persons[digits(c.Number)]]
			p.Calls = append(p.Calls, id)

			if c.Direction == db.DirectionIn {
				call.Callback = &callback
			}
		}

		var locations []emergency.Location
		if err := json.Unmarshal([]byte(c.Locations), &locations); err != nil {
			return fmt.Errorf("call %d locations: %w", c.ID, err)
		}

		for n, l := range locations {
			ref, err := b.location(b.id(fmt.Sprintf("call%dlocation%d", c.ID, n)), locationCaller, c.UpdatedAt, "", l)
			if err != nil {
				return err
			}

			call.Locations = append(call.Locations, ref)
		}

		b.eido.Calls = append(b.eido.Calls, call)
	}

	return nil
}

func (b *builder) texts() {
	for _, t := range b.in.Texts {
		b.person(t.Number, t.CreatedAt, "")
	}
}

// NENA-STA-021.1b section 2.18
func (b *builder) aml() error {
	for _, r := range b.in.AML {
		method, ok := amlMethods[r.Method]
		if !ok || r.Latitude == nil || r.Longitude == nil {
			continue
		}

		shape := &emergency.Shape{
			Type: emergency.ShapePoint, Positions: []emergency.Position{{Latitude: *r.Latitude, Longitude: *r.Longitude}},
		}
		if r.Radius != nil {
			shape.Type, shape.Radius = emergency.ShapeCircle, new(float64(*r.Radius))
		}

		l := emergency.Location{Shape: shape, Method: method, Timestamp: r.TimeOfPositioning}
		if r.Confidence != nil && *r.Confidence > 0 && *r.Confidence < 100 {
			l.Confidence = new(float64(*r.Confidence))
		}

		ref, err := b.location(b.id(fmt.Sprintf("aml%d", r.ID)), locationCaller, r.CreatedAt, "", l)
		if err != nil {
			return err
		}

		if _, _, ok := b.person(r.MSISDN, r.CreatedAt, ""); ok {
			p := &b.eido.Persons[b.persons[digits(r.MSISDN)]]
			p.Locations = append(p.Locations, ref)
		}
	}

	return nil
}

// NENA-STA-021.1b section 2.15
func (b *builder) notes() []Ref {
	refs := make([]Ref, 0, len(b.in.Notes))

	for _, n := range b.in.Notes {
		id := b.id(fmt.Sprintf("note%d", n.ID))
		note := Note{
			Prologue: b.prologue(id, n.CreatedAt, n.Author),
			Comments: strings.ReplaceAll(html.EscapeString(n.Text), "\n", "<br>"),
		}

		if a := b.agent(n.Author); a != "" {
			note.Agent = &Ref{a}
		}

		b.eido.Notes = append(b.eido.Notes, note)
		refs = append(refs, Ref{id})
	}

	return refs
}

// NENA-STA-021.1b section 2.9
// NENA-STA-021.1b section 2.14
func (b *builder) incident(location *Ref, notes []Ref) {
	i := b.in.Incident
	if i.Type == "" {
		return
	}

	by := ""

	for _, e := range b.in.Entries {
		if e.Kind == db.EntryType || e.Kind == db.EntryClosed || e.Kind == db.EntryReopened {
			by = e.Actor
		}
	}

	status := statusActive
	if i.State != db.IncidentOpen {
		status = statusClosed
	}

	inc := &Incident{
		Prologue: b.prologue(b.id("incident"), i.UpdatedAt, by), Type: i.Type, Status: []string{status}, Notes: notes,
	}

	if location != nil {
		inc.Locations = []Ref{*location}
	}

	if i.State == db.IncidentClosed && i.ClosedAt != nil {
		if apco, ok := emergency.DispositionAPCO(i.Dispose); ok {
			label, _ := emergency.DispositionLabel(i.Dispose)
			inc.Dispositions = []Disposition{{
				Prologue: b.prologue(b.id("disposition"), *i.ClosedAt, i.ClosedBy), Common: apco, Primary: true,
				Category: i.Dispose, Description: label,
			}}
		}
	}

	emails := []string{}

	for _, c := range b.in.Calls {
		emails = append(emails, c.AnsweredBy, c.PlacedBy)
	}

	for _, n := range b.in.Notes {
		emails = append(emails, n.Author)
	}

	inc.Agents = b.agentRefs(emails...)
	b.eido.Incident = inc
}
