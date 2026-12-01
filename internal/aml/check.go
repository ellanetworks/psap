package aml

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

type Rule struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Check    string `json:"check"`
	Citation string `json:"citation"`
}

type Finding struct {
	Rule      string `json:"rule"`
	Severity  string `json:"severity"`
	Attribute string `json:"attribute"`
	Value     string `json:"value"`
	Message   string `json:"message"`
	Citation  string `json:"citation"`
}

var Rules = []Rule{
	{"AML-1", SeverityError, `The message starts with the header A"ML= and a version of 1 to 3 digits.`, "ETSI TS 103 625 Table A.1"},
	{"AML-2", SeverityError, "Each normative attribute is present, with a value of the format, size and range of its table.", "ETSI TS 103 625 clause 6.1.1, Tables A.2 to A.5"},
	{"AML-3", SeverityError, "ml is the length of the whole message.", "ETSI TS 103 625 Table A.5"},
	{"AML-4", SeverityWarning, "A message with pm=N has lt=+00.00000, lg=+000.00000, rd=N and lc=0.", "ETSI TS 103 625 Tables A.2, A.3 and A.4"},
	{"AML-5", SeverityWarning, "lt and lg have 5 decimal places.", "ETSI TS 103 625 clause 6.1.1, Table A.2"},
	{"AML-6", SeverityWarning, "Values have no white space and no zero padding.", "ETSI TS 103 625 Annex A"},
	{"AML-7", SeverityWarning, "A message with an 8-bit data_coding is packed GSM 7-bit.", "ETSI TS 103 625 clause 6.2.2"},
}

var rulesByID = func() map[string]Rule {
	m := map[string]Rule{}
	for _, r := range Rules {
		m[r.ID] = r
	}

	return m
}()

func finding(rule, attribute, value, message string) Finding {
	r := rulesByID[rule]

	return Finding{Rule: rule, Severity: r.Severity, Attribute: attribute, Value: value, Message: message, Citation: r.Citation}
}

type attributeFormat struct {
	name    string
	pattern *regexp.Regexp
	maxLen  int
	want    string
}

var formats = []attributeFormat{
	{"lt", regexp.MustCompile(`^[+-][0-9]{1,2}\.[0-9]+$`), 9, "a sign, 1 or 2 digits, a decimal point and decimals"},
	{"lg", regexp.MustCompile(`^[+-][0-9]{1,3}\.[0-9]+$`), 10, "a sign, 1 to 3 digits, a decimal point and decimals"},
	{"rd", regexp.MustCompile(`^([0-9]+|N)$`), 5, "metres, or N"},
	{"top", regexp.MustCompile(`^[0-9]{14}$`), 14, "YYYYMMDDhhmmss"},
	{"lc", regexp.MustCompile(`^[0-9]{1,2}$`), 2, "a percentage from 0 to 99"},
	{"pm", regexp.MustCompile(`^[GWCN]$`), 1, "G, W, C or N"},
	{"si", regexp.MustCompile(`^[0-9]+$`), 15, "digits"},
	{"ei", regexp.MustCompile(`^[0-9]+$`), 16, "digits"},
	{"mcc", regexp.MustCompile(`^[0-9]{3}$`), 3, "3 digits"},
	{"mnc", regexp.MustCompile(`^[0-9]{2,3}$`), 3, "2 or 3 digits"},
	{"ml", regexp.MustCompile(`^[0-9]+$`), 3, "digits"},
}

var (
	versionRE  = regexp.MustCompile(`^[0-9]{1,3}$`)
	decimalsRE = regexp.MustCompile(`\.[0-9]{5}$`)
	paddedRE   = regexp.MustCompile(`^[+-]?0[0-9]`)
)

var formatsByName = func() map[string]attributeFormat {
	m := map[string]attributeFormat{}
	for _, f := range formats {
		m[f.name] = f
	}

	return m
}()

func validValue(name, v string) bool {
	f, ok := formatsByName[name]
	if !ok {
		return true
	}

	if len(v) > f.maxLen || !f.pattern.MatchString(v) {
		return false
	}

	limit := map[string]float64{"lt": 90, "lg": 180}[name]
	if limit == 0 {
		return true
	}

	x, err := strconv.ParseFloat(v, 64)

	return err == nil && math.Abs(x) <= limit
}

// ETSI TS 103 625 clause 6.1.1
// ETSI TS 103 625 Annex A
func Check(r Report) []Finding {
	out := []Finding{}

	if !strings.HasPrefix(r.Raw, Header) || !versionRE.MatchString(r.Version) {
		out = append(out, finding("AML-1", `A"ML`, r.Version, `The message must start with A"ML= and a version of 1 to 3 digits.`))
	}

	values := map[string]string{}
	for _, a := range r.Attributes {
		if _, seen := values[a.Name]; !seen {
			values[a.Name] = a.Value
		}
	}

	valid := map[string]bool{}

	for _, f := range formats {
		v, ok := values[f.name]

		switch {
		case !ok:
			out = append(out, finding("AML-2", f.name, "", fmt.Sprintf("%s is missing.", f.name)))
		case len(v) > f.maxLen || !f.pattern.MatchString(v):
			out = append(out, finding("AML-2", f.name, v, fmt.Sprintf("%s must be %s, at most %d characters.", f.name, f.want, f.maxLen)))
		case f.name == "lt" && !validValue("lt", v):
			out = append(out, finding("AML-2", "lt", v, "lt must be between -90 and +90."))
		case f.name == "lg" && !validValue("lg", v):
			out = append(out, finding("AML-2", "lg", v, "lg must be between -180 and +180."))
		case f.name == "rd" && v == "N" && r.Method != "" && r.Method != MethodNone:
			out = append(out, finding("AML-2", "rd", v, "rd must be metres when pm is G, W or C."))
		default:
			valid[f.name] = true
		}
	}

	if valid["top"] && r.TimeOfPositioning == nil {
		out = append(out, finding("AML-2", "top", values["top"], "top is not a valid date and time."))
	}

	for _, name := range []string{"lt", "lg"} {
		if valid[name] && !decimalsRE.MatchString(values[name]) {
			out = append(out, finding("AML-5", name, values[name], fmt.Sprintf("%s should have 5 decimal places.", name)))
		}
	}

	if valid["ml"] && r.Length != nil && *r.Length != utf8.RuneCountInString(r.Raw) {
		out = append(out, finding("AML-3", "ml", values["ml"],
			fmt.Sprintf("ml is %d, but the message has %d characters.", *r.Length, utf8.RuneCountInString(r.Raw))))
	}

	if r.Method == MethodNone {
		for _, want := range []Attribute{{Name: "lt", Value: "+00.00000"}, {Name: "lg", Value: "+000.00000"}, {Name: "rd", Value: "N"}, {Name: "lc", Value: "0"}} {
			if v, ok := values[want.Name]; ok && v != want.Value {
				out = append(out, finding("AML-4", want.Name, v, fmt.Sprintf("With pm=N, %s should be %s.", want.Name, want.Value)))
			}
		}
	}

	for _, a := range r.Attributes {
		if a.Spaced {
			out = append(out, finding("AML-6", a.Name, a.Value, fmt.Sprintf("%s should have no white space.", a.Name)))
		}
	}

	for _, name := range []string{`A"ML`, "lt", "lg", "rd", "lc", "ml"} {
		v := values[name]
		if r.Method == MethodNone && (name == "lt" && v == "+00.00000" || name == "lg" && v == "+000.00000") {
			continue
		}

		if paddedRE.MatchString(v) {
			out = append(out, finding("AML-6", name, v, fmt.Sprintf("%s should not be padded with zeros.", name)))
		}
	}

	if r.Encoding == EncodingOctets {
		out = append(out, finding("AML-7", "", "", "The message should be packed GSM 7-bit, 7 bits per character."))
	}

	return out
}
