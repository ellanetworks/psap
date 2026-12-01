package aml

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ETSI TS 103 625 clause 6.2.1
const figure2 = `A"ML=1;lt=+54.76397;lg=-0.18305;rd=50;top=20130717141935;lc=90;pm=W;si=123456789012345;` +
	`ei=1234567890123456;mcc=234;mnc=30;ml=128`

var figure2Time = time.Date(2013, 7, 17, 14, 19, 35, 0, time.UTC)

func septetIndex(t *testing.T, s string) []byte {
	t.Helper()

	out := make([]byte, 0, len(s))

	for _, r := range s {
		i := slices.Index(gsm7Basic, r)
		if i < 0 {
			t.Fatalf("%q is not in the GSM 7-bit default alphabet", r)
		}

		out = append(out, byte(i))
	}

	return out
}

// TS 23.038 clause 6.1.2.1.1
func packLittleEndian(septets []byte) []byte {
	out := make([]byte, (len(septets)*7+7)/8)

	for i, s := range septets {
		bit := i * 7
		out[bit/8] |= s << (bit % 8)

		if bit%8 > 1 {
			out[bit/8+1] |= s >> (8 - bit%8)
		}
	}

	return out
}

// ETSI TS 103 625 clause 6.2.2
func packBigEndian(septets []byte) []byte {
	out := make([]byte, (len(septets)*7+7)/8)

	for i, s := range septets {
		for k := range 7 {
			bit := i*7 + k
			if s>>(6-k)&1 == 1 {
				out[bit/8] |= 1 << (7 - bit%8)
			}
		}
	}

	return out
}

func TestUnpack(t *testing.T) {
	t.Parallel()

	septets := septetIndex(t, figure2)

	for _, tc := range []struct {
		name     string
		body     []byte
		encoding string
	}{
		{"octets", []byte(figure2), EncodingOctets},
		{"packed", packLittleEndian(septets), EncodingPacked},
		{"packed big endian", packBigEndian(septets), EncodingPackedBigEndian},
	} {
		raw, enc := Unpack(tc.body)
		if raw != figure2 || enc != tc.encoding {
			t.Errorf("%s: Unpack = %q, %s", tc.name, raw, enc)
		}
	}
}

func TestParseFigure2(t *testing.T) {
	t.Parallel()

	r := Parse(figure2, EncodingText)

	if r.Version != "1" || *r.Latitude != 54.76397 || *r.Longitude != -0.18305 || *r.Radius != 50 ||
		!r.TimeOfPositioning.Equal(figure2Time) || *r.Confidence != 90 || r.Method != MethodWiFi ||
		r.IMSI != "123456789012345" || r.IMEI != "1234567890123456" || r.MCC != "234" || r.MNC != "30" ||
		*r.Length != 128 || !r.Located() {
		t.Fatalf("report = %+v", r)
	}

	if f := Check(r); len(f) != 0 {
		t.Fatalf("findings = %+v", f)
	}
}

func TestParseIgnoresOrderAndUnknownAttributes(t *testing.T) {
	t.Parallel()

	r := Parse(`A"ML=1;pm=G;xx=1;lt=+1.00000`, EncodingText)
	if r.Method != MethodGNSS || *r.Latitude != 1 {
		t.Fatalf("report = %+v", r)
	}
}

func message(attrs ...string) string {
	body := strings.Join(attrs, ";")
	for n := len(body) + 7; n < len(body)+10; n++ {
		s := body + ";ml=" + strconv.Itoa(n)
		if len(s) == n {
			return s
		}
	}

	return body
}

var good = []string{
	`A"ML=1`, "lt=+55.74317", "lg=-4.26881", "rd=50", "top=20261201120000", "lc=95", "pm=G",
	"si=001010000000001", "ei=356708041746734", "mcc=001", "mnc=01",
}

func with(change map[string]string) string {
	out := []string{}

	for _, a := range good {
		name, _, _ := strings.Cut(a, "=")
		if v, ok := change[name]; ok {
			if v != "-" {
				out = append(out, name+"="+v)
			}

			continue
		}

		out = append(out, a)
	}

	return message(out...)
}

func rules(f []Finding) []string {
	var out []string
	for _, x := range f {
		out = append(out, x.Rule+" "+x.Attribute)
	}

	return out
}

func TestCheck(t *testing.T) {
	t.Parallel()

	if f := Check(Parse(with(nil), EncodingText)); len(f) != 0 {
		t.Fatalf("a valid message has findings: %v (%s)", rules(f), with(nil))
	}

	for name, tc := range map[string]struct {
		raw  string
		want []string
	}{
		"no header":         {strings.Replace(with(nil), `A"ML=1`, "AML=1", 1), []string{"AML-1 A\"ML", "AML-3 ml"}},
		"long version":      {with(map[string]string{`A"ML`: "1234"}), []string{"AML-1 A\"ML"}},
		"missing imsi":      {with(map[string]string{"si": "-"}), []string{"AML-2 si"}},
		"latitude format":   {with(map[string]string{"lt": "55.74317"}), []string{"AML-2 lt"}},
		"latitude range":    {with(map[string]string{"lt": "+95.00000"}), []string{"AML-2 lt"}},
		"longitude range":   {with(map[string]string{"lg": "-181.00000"}), []string{"AML-2 lg"}},
		"radius":            {with(map[string]string{"rd": "50m"}), []string{"AML-2 rd"}},
		"time format":       {with(map[string]string{"top": "2026120112"}), []string{"AML-2 top"}},
		"time value":        {with(map[string]string{"top": "20261301120000"}), []string{"AML-2 top"}},
		"confidence":        {with(map[string]string{"lc": "100"}), []string{"AML-2 lc"}},
		"method":            {with(map[string]string{"pm": "X"}), []string{"AML-2 pm"}},
		"imei":              {with(map[string]string{"ei": "35670804174673412"}), []string{"AML-2 ei"}},
		"mnc":               {with(map[string]string{"mnc": "1"}), []string{"AML-2 mnc"}},
		"wrong length":      {regexp.MustCompile(`ml=[0-9]+$`).ReplaceAllString(with(nil), "ml=999"), []string{"AML-3 ml"}},
		"missing length":    {strings.Join(good, ";"), []string{"AML-2 ml"}},
		"no location":       {with(map[string]string{"pm": "N", "rd": "50"}), []string{"AML-4 lt", "AML-4 lg", "AML-4 rd", "AML-4 lc"}},
		"four decimals":     {with(map[string]string{"lt": "+55.7431"}), []string{"AML-5 lt"}},
		"infinite latitude": {with(map[string]string{"lt": "+Inf"}), []string{"AML-2 lt"}},
		"no radius":         {with(map[string]string{"rd": "N"}), []string{"AML-2 rd"}},
		"padded longitude":  {with(map[string]string{"lg": "-004.26881"}), []string{"AML-6 lg"}},
		"padded radius":     {with(map[string]string{"rd": "050"}), []string{"AML-6 rd"}},
		"padded version":    {with(map[string]string{`A"ML`: "01"}), []string{"AML-6 A\"ML"}},
		"spaced value":      {with(map[string]string{"lc": " 95"}), []string{"AML-6 lc"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := rules(Check(Parse(tc.raw, EncodingText)))
			slices.Sort(got)

			want := slices.Clone(tc.want)
			slices.Sort(want)

			if !slices.Equal(got, want) {
				t.Fatalf("findings = %v, want %v\nmessage: %s", got, want, tc.raw)
			}
		})
	}

	noLocation := with(map[string]string{"pm": "N", "lt": "+00.00000", "lg": "+000.00000", "rd": "N", "lc": "0"})
	if f := Check(Parse(noLocation, EncodingText)); len(f) != 0 {
		t.Fatalf("a valid no-location message has findings: %v", rules(f))
	}
}

func TestRulesHaveCitations(t *testing.T) {
	t.Parallel()

	for _, r := range Rules {
		if r.Citation == "" || r.Check == "" || r.Severity == "" {
			t.Errorf("rule %s is incomplete", r.ID)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(figure2)
	f.Add(`A"ML=;;=;lt=`)

	f.Fuzz(func(_ *testing.T, s string) {
		_ = Check(Parse(s, EncodingText))
		_, _ = Unpack([]byte(s))
	})
}

func TestDuplicateAttributeKeepsFirst(t *testing.T) {
	t.Parallel()

	if r := Parse(`A"ML=1;pm=G;pm=X`, EncodingText); r.Method != MethodGNSS {
		t.Fatalf("method = %q, want the first pm", r.Method)
	}
}

func TestUnpackWithoutHeader(t *testing.T) {
	t.Parallel()

	if raw, enc := Unpack([]byte("hello")); raw != "hello" || enc != EncodingOctets {
		t.Fatalf("Unpack = %q, %s", raw, enc)
	}
}

func TestParseKeepsOnlyValidValues(t *testing.T) {
	t.Parallel()

	r := Parse(`A"ML=1;lt=+Inf;lg=NaN;rd=+50;lc=100;pm=G`, EncodingText)
	if r.Latitude != nil || r.Longitude != nil || r.Radius != nil || r.Confidence != nil || r.Located() {
		t.Fatalf("report = %+v", r)
	}
}

func TestLocated(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]bool{
		`A"ML=1;lt=+1.00000;lg=+2.00000;pm=G`:    true,
		`A"ML=1;lt=+00.00000;lg=+000.00000;pm=G`: false,
		`A"ML=1;lt=+1.00000;lg=+2.00000`:         false,
		`A"ML=1;lt=+1.00000;lg=+2.00000;pm=N`:    false,
		`A"ML=1;lt=+1.00000;lg=+2.00000;pm=X`:    false,
	} {
		if got := Parse(raw, EncodingText).Located(); got != want {
			t.Errorf("Located(%s) = %v, want %v", raw, got, want)
		}
	}
}

func TestCheckEncoding(t *testing.T) {
	t.Parallel()

	if f := Check(Parse(with(nil), EncodingOctets)); len(f) != 1 || f[0].Rule != "AML-7" {
		t.Errorf("octets: findings = %v, want AML-7", rules(f))
	}

	if f := Check(Parse(with(nil), EncodingPackedBigEndian)); len(f) != 0 {
		t.Errorf("big endian: findings = %v", rules(f))
	}
}

func TestUnpackOctetsAsGSM7(t *testing.T) {
	t.Parallel()

	raw, enc := Unpack([]byte{'A', '"', 'M', 'L', '=', '1', ';', 0x00, 0x11, 0x80})
	if raw != "A\"ML=1;@_\uFFFD" || enc != EncodingOctets {
		t.Fatalf("Unpack = %q, %s", raw, enc)
	}
}
