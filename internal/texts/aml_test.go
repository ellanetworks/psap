package texts_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/aml"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/esme"
	"github.com/ellanetworks/smsc/smpp"
)

var amlOrigin = esme.Origin{SMSC: "ella-smsc", Account: esme.AccountAML}

func amlMessage(top time.Time) string {
	body := `A"ML=1;lt=+55.74317;lg=-4.26881;rd=12;top=` + top.Format("20060102150405") +
		`;lc=68;pm=G;si=001010000000001;ei=356708041746734;mcc=001;mnc=01`

	return body + ";ml=" + strconv.Itoa(len(body)+7)
}

var gsm7Alphabet = []rune("@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞ\x1bÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?" +
	"¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà")

// TS 23.038 clause 6.1.2.1.1
func pack(s string) []byte {
	out := make([]byte, (len(s)*7+7)/8)

	for i, r := range s {
		c := byte(slices.Index(gsm7Alphabet, r))
		bit := i * 7
		out[bit/8] |= c << (bit % 8)

		if bit%8 > 1 {
			out[bit/8+1] |= c >> (8 - bit%8)
		}
	}

	return out
}

func reports(t *testing.T, f *fixture) []db.AMLReport {
	t.Helper()

	list, err := f.db.ListAMLReports(t.Context(), db.AMLFilter{})
	if err != nil {
		t.Fatal(err)
	}

	return list
}

func TestAMLAsText(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	msg := amlMessage(f.now.Add(-time.Minute))

	f.svc.Deliver(t.Context(), amlOrigin, nil, deliver("15550001", 0, gsm7(t, msg)))

	list := reports(t, f)
	if len(list) != 1 {
		t.Fatalf("reports = %+v", list)
	}

	r := list[0]
	if r.MSISDN != "15550001" || r.Encoding != aml.EncodingText || *r.Latitude != 55.74317 || *r.Radius != 12 ||
		r.Method != "G" || r.Findings != "[]" {
		t.Fatalf("report = %+v", r)
	}

	if incidents, _ := f.db.ListIncidents(t.Context(), db.IncidentFilter{}); len(incidents) != 0 {
		t.Fatalf("an AML message opened an incident: %+v", incidents)
	}
}

// ETSI TS 103 625 clause 6.2.2
func TestAMLAsDataSMS(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	msg := amlMessage(f.now.Add(-time.Hour))

	ud := append([]byte{0x06, 0x05, 0x04, 0x1f, 0x90, 0x00, 0x00}, pack(msg)...)
	d := deliver("15550001", 0x40, ud)
	d.DataCoding = 0x04

	f.svc.Deliver(t.Context(), amlOrigin, nil, d)

	list := reports(t, f)
	if len(list) != 1 || list[0].Raw != msg || list[0].Encoding != aml.EncodingPacked {
		t.Fatalf("reports = %+v", list)
	}

	if list[0].Findings != "[]" {
		t.Fatalf("findings = %s", list[0].Findings)
	}

	if texts, _ := f.db.ListTexts(t.Context(), db.TextFilter{}); len(texts) != 0 {
		t.Fatalf("an AML message was stored as a text: %+v", texts)
	}
}

func TestAMLWithoutHeader(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	f.svc.Deliver(t.Context(), amlOrigin, nil, deliver("15550001", 0, gsm7(t, "hello")))

	list := reports(t, f)
	if len(list) != 1 || list[0].Method != "" {
		t.Fatalf("reports = %+v", list)
	}

	var findings []aml.Finding
	if err := json.Unmarshal([]byte(list[0].Findings), &findings); err != nil {
		t.Fatal(err)
	}

	if len(findings) == 0 || findings[0].Rule != "AML-1" {
		t.Fatalf("findings = %s, want AML-1 first", list[0].Findings)
	}
}

func TestTextsAccountMakesNoAMLReport(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.svc.Deliver(t.Context(), origin, nil, deliver("15550001", 0, gsm7(t, amlMessage(f.now))))

	if list := reports(t, f); len(list) != 0 {
		t.Fatalf("reports = %+v", list)
	}
}

func amlPart(part byte, data []byte) *smpp.DeliverSM {
	udh := []byte{0x0b, 0x00, 0x03, 0x2a, 0x02, part, 0x05, 0x04, 0x1f, 0x90, 0x00, 0x00}
	d := deliver("15550001", 0x40, append(udh, data...))
	d.DataCoding = 0x04

	return d
}

// TS 23.040 clause 9.2.3.24.1
func TestAMLAsConcatenatedDataSMS(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	msg := amlMessage(f.now.Add(-time.Minute))
	packed := pack(msg)

	f.svc.Deliver(t.Context(), amlOrigin, nil, amlPart(2, packed[60:]))
	f.svc.Deliver(t.Context(), amlOrigin, nil, amlPart(1, packed[:60]))

	list := reports(t, f)
	if len(list) != 1 || list[0].Raw != msg || list[0].Encoding != aml.EncodingPacked || list[0].Findings != "[]" {
		t.Fatalf("reports = %+v", list)
	}
}

func TestIncompleteAMLMakesNoReport(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	f.svc.Deliver(t.Context(), amlOrigin, nil, amlPart(1, pack(amlMessage(f.now))[:60]))
	f.now = f.now.Add(3 * time.Minute)
	f.svc.Expire(t.Context())

	if list := reports(t, f); len(list) != 0 {
		t.Fatalf("reports = %+v", list)
	}
}

func TestMSISDNWithoutPlus(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.svc.Deliver(t.Context(), origin, nil, deliver("+15550009", 0, gsm7(t, "help")))

	list, err := f.db.ListTexts(t.Context(), db.TextFilter{Number: "15550009"})
	if err != nil || len(list) != 1 {
		t.Fatalf("texts = %+v, %v", list, err)
	}
}
