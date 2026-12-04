package texts_test

import (
	"context"
	"errors"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
	"github.com/ellanetworks/psap/internal/esme"
	"github.com/ellanetworks/psap/internal/sms"
	"github.com/ellanetworks/psap/internal/texts"
	"github.com/ellanetworks/smsc/smpp"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

type sender struct {
	mu        sync.Mutex
	submitted []*smpp.SubmitSM
	fail      error
	bound     map[string]bool
}

func (s *sender) Sessions(smsc string) ([]esme.Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	status := esme.StatusDisconnected
	if s.bound[smsc] {
		status = esme.StatusBound
	}

	return []esme.Session{{Account: esme.AccountAML, Status: esme.StatusBound}, {Account: esme.AccountTexts, Status: status}}, true
}

func (s *sender) Submit(_ context.Context, _ esme.Origin, sm *smpp.SubmitSM) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.submitted = append(s.submitted, sm)
	if s.fail != nil {
		return "", s.fail
	}

	return string(rune('0' + len(s.submitted))), nil
}

type fixture struct {
	db     *db.DB
	svc    *texts.Service
	sender *sender
	now    time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "psap.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = d.Close() })

	f := &fixture{db: d, sender: &sender{}, now: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	f.svc = texts.New(texts.Config{ElementID: "psap.test", Store: d, Sender: f.sender, Now: func() time.Time { return f.now }})

	return f
}

var origin = esme.Origin{SMSC: "ella-smsc", Account: esme.AccountTexts}

func gsm7(t *testing.T, s string) []byte {
	t.Helper()

	parts, enc, err := sms.Encode(s, 0)
	if err != nil || enc != sms.EncodingGSM7 || len(parts) != 1 {
		t.Fatalf("encode %q: %d parts, %s, %v", s, len(parts), enc, err)
	}

	return parts[0].ShortMessage
}

func deliver(msisdn string, esm byte, data []byte) *smpp.DeliverSM {
	return &smpp.DeliverSM{Message: smpp.Message{
		Source: smpp.Address{TON: 1, NPI: 1, Addr: msisdn}, Destination: smpp.Address{Addr: "911"}, ESMClass: esm,
		PriorityFlag: 3, ShortMessage: data,
	}}
}

func (f *fixture) texts(t *testing.T) []db.Text {
	t.Helper()

	list, err := f.db.ListTexts(t.Context(), db.TextFilter{})
	if err != nil {
		t.Fatal(err)
	}

	return list
}

func TestReceive(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	changed := f.svc.Notifier().Changed()

	resp := f.svc.Deliver(t.Context(), origin, nil, deliver("15550001", 0, gsm7(t, "Help, I'm at 5th & Main")))
	if resp.Status != smpp.StatusOK {
		t.Fatalf("status = %s", resp.Status)
	}

	select {
	case <-changed:
	default:
		t.Fatal("no notification")
	}

	list := f.texts(t)
	if len(list) != 1 {
		t.Fatalf("texts = %+v", list)
	}

	got := list[0]
	if got.Direction != db.DirectionIn || got.Number != "15550001" || got.EmergencyNumber != "911" || got.SMSC != "ella-smsc" ||
		got.Encoding != "gsm7" || got.Body != "Help, I'm at 5th & Main" || got.Status != db.TextReceived {
		t.Fatalf("text = %+v", got)
	}

	pdus := texts.DecodePDUs(got.PDUs)
	if len(pdus) != 1 || pdus[0].Command != "deliver_sm" || pdus[0].PriorityFlag != 3 || pdus[0].Source.TON != 1 {
		t.Fatalf("pdus = %+v", pdus)
	}

	want := `
# HELP ellapsap_texts_total Texts received and sent, by SMSC and direction (in, out). A concatenated text counts once.
# TYPE ellapsap_texts_total counter
ellapsap_texts_total{direction="in",smsc="ella-smsc"} 1
`
	if err := testutil.CollectAndCompare(f.svc.Collectors()[0], strings.NewReader(want)); err != nil {
		t.Fatal(err)
	}
}

func TestReceiveRefusesNoSender(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	if resp := f.svc.Deliver(t.Context(), origin, nil, deliver("", 0, gsm7(t, "x"))); resp.Status != smpp.StatusInvSrcAdr {
		t.Fatalf("status = %s", resp.Status)
	}
}

func TestReceiveConcatenated(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	parts, _, err := sms.Encode(strings.Repeat("a", 153)+strings.Repeat("b", 153)+"c", 9)

	if err != nil || len(parts) != 3 {
		t.Fatalf("parts = %d, %v", len(parts), err)
	}

	for _, i := range []int{2, 0} {
		f.svc.Deliver(t.Context(), origin, nil, deliver("15550001", parts[i].ESMClass, parts[i].ShortMessage))
	}

	if list := f.texts(t); len(list) != 0 {
		t.Fatalf("stored before the last part: %+v", list)
	}

	f.svc.Deliver(t.Context(), origin, nil, deliver("15550001", parts[1].ESMClass, parts[1].ShortMessage))

	list := f.texts(t)
	if len(list) != 1 || list[0].Body != strings.Repeat("a", 153)+strings.Repeat("b", 153)+"c" ||
		len(texts.DecodePDUs(list[0].PDUs)) != 3 {
		t.Fatalf("texts = %+v", list)
	}
}

// SMPP 3.4 section 5.3.2.22
func TestReceiveSAR(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	for i, s := range []string{"first ", "second"} {
		d := deliver("15550001", 0, gsm7(t, s))
		d.Options.SarMsgRefNum, d.Options.SarTotalSegments, d.Options.SarSegmentSeqnum = new(uint16(300)), new(byte(2)),
			new(byte(i+1))
		f.svc.Deliver(t.Context(), origin, nil, d)
	}

	if list := f.texts(t); len(list) != 1 || list[0].Body != "first second" {
		t.Fatalf("texts = %+v", list)
	}
}

func TestReceiveIncomplete(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	parts, _, _ := sms.Encode(strings.Repeat("x", 200), 4)

	f.svc.Deliver(t.Context(), origin, nil, deliver("15550001", parts[1].ESMClass, parts[1].ShortMessage))
	f.svc.Expire(t.Context())

	if list := f.texts(t); len(list) != 0 {
		t.Fatalf("expired too early: %+v", list)
	}

	f.now = f.now.Add(3 * time.Minute)
	f.svc.Expire(t.Context())

	list := f.texts(t)
	if len(list) != 1 || list[0].Status != db.TextIncomplete || !strings.HasPrefix(list[0].Body, "�") {
		t.Fatalf("texts = %+v", list)
	}
}

func TestSend(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.svc.Deliver(t.Context(), origin, nil, deliver("15550001", 0, gsm7(t, "help")))

	sent, err := f.svc.Send(t.Context(), texts.Send{To: "15550001", Text: strings.Repeat("r", 200)})
	if err != nil {
		t.Fatal(err)
	}

	if sent.Direction != db.DirectionOut || sent.EmergencyNumber != "911" || sent.SMSC != "ella-smsc" || sent.Status != db.TextSent ||
		len(sent.Parts) != 2 || sent.Parts[0].MessageID != "1" || sent.Parts[1].MessageID != "2" {
		t.Fatalf("sent = %+v", sent)
	}

	incident, err := f.db.GetIncident(t.Context(), sent.IncidentID)
	if err != nil || incident.Texts != 2 || !strings.HasSuffix(incident.URN, ":psap.test") {
		t.Fatalf("the reply's incident = %+v, %v", incident, err)
	}

	other, err := f.svc.Send(t.Context(), texts.Send{To: "15550002", From: "911", SMSC: "ella-smsc", Text: "are you safe?"})
	if err != nil || other.IncidentID == sent.IncidentID {
		t.Fatalf("a text to another number = %+v, %v, want a new incident", other, err)
	}

	if err := f.db.CloseIncident(t.Context(), other.IncidentID, "taker@example.com", "misdial", ""); err != nil {
		t.Fatal(err)
	}

	if _, err := f.svc.Send(t.Context(), texts.Send{
		IncidentID: other.IncidentID, To: "15550002", From: "911", SMSC: "ella-smsc", Text: "x",
	}); !errors.Is(err, db.ErrIncidentClosed) {
		t.Fatalf("a text from a closed incident = %v, want %v", err, db.ErrIncidentClosed)
	}

	sm := f.sender.submitted[0]
	if sm.Source != (smpp.Address{TON: 0, NPI: 1, Addr: "911"}) || sm.Destination != (smpp.Address{TON: 1, NPI: 1, Addr: "15550001"}) ||
		sm.RegisteredDelivery != 1 || sm.ESMClass != sms.ESMClassUDHI || sm.DataCoding != 0 {
		t.Fatalf("submit_sm = %+v", sm.Message)
	}

	receipt := deliver("15550001", 0x04, []byte("id:1 sub:001 dlvrd:001 submit date:2612011200 done date:2612011200 stat:DELIVRD err:000 text:"))
	f.svc.Deliver(t.Context(), origin, nil, receipt)

	receipt = deliver("15550001", 0x04, nil)
	receipt.Options.ReceiptedMessageID, receipt.Options.MessageState = new("2"), new(smpp.StateDelivered)
	f.svc.Deliver(t.Context(), origin, nil, receipt)

	got, err := f.db.GetText(t.Context(), sent.ID)
	if err != nil || got.Status != db.TextDelivered {
		t.Fatalf("after receipts = %+v, %v", got, err)
	}
}

func TestSendFailures(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	if _, err := f.svc.Send(t.Context(), texts.Send{To: "15550001", Text: "hello"}); !errors.Is(err, texts.ErrNoSource) {
		t.Fatalf("Send without a source = %v, want %v", err, texts.ErrNoSource)
	}

	if _, err := f.svc.Send(t.Context(), texts.Send{To: "15550001", From: "911", Text: "hello"}); !errors.Is(err, texts.ErrNoSMSC) {
		t.Fatalf("Send without an SMSC = %v, want %v", err, texts.ErrNoSMSC)
	}

	if _, err := f.svc.Send(t.Context(), texts.Send{To: "15550001", From: "911"}); !errors.Is(err, texts.ErrEmpty) {
		t.Fatalf("Send of nothing = %v, want %v", err, texts.ErrEmpty)
	}

	if _, err := f.db.CreateSMSC(t.Context(), db.SMSC{
		Name: "only", Enabled: true, Addresses: []string{"a:1"}, Texts: db.Account{SystemID: "tcc"},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := f.svc.Send(t.Context(), texts.Send{To: "15550001", From: "911", Text: "hello"}); !errors.Is(err, texts.ErrNoSMSC) {
		t.Fatalf("Send through an SMSC that is not connected = %v, want %v", err, texts.ErrNoSMSC)
	}

	f.sender.bound = map[string]bool{"only": true}
	f.sender.fail = esme.ErrNotBound

	sent, err := f.svc.Send(t.Context(), texts.Send{To: "15550001", From: "911", Text: "hello"})
	if err != nil || sent.SMSC != "only" || sent.Status != db.TextFailed || !strings.Contains(sent.Error, "bound") {
		t.Fatalf("failed send = %+v, %v", sent, err)
	}

	receipt := deliver("15550001", 0x04, []byte("id:99 stat:ENROUTE"))
	f.svc.Deliver(t.Context(), origin, nil, receipt)
}

func TestReceiptForUnknownMessage(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	resp := f.svc.Deliver(t.Context(), origin, nil, deliver("15550001", 0x04, []byte("id:7 stat:UNDELIV")))
	if resp.Status != smpp.StatusOK || len(f.texts(t)) != 0 {
		t.Fatalf("status = %s, texts = %+v", resp.Status, f.texts(t))
	}
}

func TestSendPicksTheSMSC(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	for _, name := range []string{"down", "up", "aml"} {
		if _, err := f.db.CreateSMSC(t.Context(), db.SMSC{
			Name: name, Enabled: true, Addresses: []string{"a:1"}, Texts: db.Account{SystemID: "tcc"},
		}); err != nil {
			t.Fatal(err)
		}
	}

	f.sender.bound = map[string]bool{"up": true}

	sent, err := f.svc.Send(t.Context(), texts.Send{To: "15550001", From: "911", Text: "are you safe?"})
	if err != nil || sent.SMSC != "up" {
		t.Fatalf("a text to a phone that never texted = %+v, %v, want the only connected SMSC", sent, err)
	}

	if _, err := f.db.InsertAMLReport(t.Context(), db.AMLReport{MSISDN: "15550002", SMSC: "aml", Method: "N"}); err != nil {
		t.Fatal(err)
	}

	sent, err = f.svc.Send(t.Context(), texts.Send{To: "15550002", From: "911", Text: "are you safe?"})
	if err != nil || sent.SMSC != "aml" {
		t.Fatalf("a text to a phone that sent AML = %+v, %v, want the SMSC of the AML report", sent, err)
	}

	f.sender.bound["down"] = true

	if _, err := f.svc.Send(t.Context(), texts.Send{To: "15550003", From: "911", Text: "x"}); !errors.Is(err, texts.ErrNoSMSC) {
		t.Fatalf("a text with two connected SMSCs = %v, want %v", err, texts.ErrNoSMSC)
	}
}

func TestSendThroughTheSMSCOfTheCallsTrunk(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	for _, name := range []string{"ims-smsc", "other"} {
		if _, err := f.db.CreateSMSC(t.Context(), db.SMSC{
			Name: name, Enabled: true, Addresses: []string{"a:1"}, Texts: db.Account{SystemID: "tcc"},
		}); err != nil {
			t.Fatal(err)
		}
	}

	f.sender.bound = map[string]bool{"ims-smsc": true, "other": true}

	if _, err := f.db.CreateSIPTrunk(t.Context(), db.SIPTrunk{
		Name: "ims", Enabled: true, InboundCIDRs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}, SMSC: "ims-smsc",
		CallbackNumber: "+16135550911",
	}); err != nil {
		t.Fatal(err)
	}

	c, err := f.db.InsertCall(t.Context(), db.Call{
		CallID: "c1", Trunk: "ims", Service: "urn:service:sos",
		Number: "+15550004",
	}, emergency.NewIncidentURN("psap.test", f.now))
	if err != nil {
		t.Fatal(err)
	}

	sent, err := f.svc.Send(t.Context(), texts.Send{IncidentID: c.IncidentID, To: "15550004", Text: "are you safe?"})
	if err != nil || sent.SMSC != "ims-smsc" || sent.EmergencyNumber != "16135550911" || sent.IncidentID != c.IncidentID {
		t.Fatalf("a text to a caller = %+v, %v, want the SMSC of the call's trunk", sent, err)
	}
}
