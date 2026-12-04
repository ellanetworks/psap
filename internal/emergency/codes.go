package emergency

type Code struct {
	Code  string
	Label string
}

type Disposition struct {
	Code
	APCO string
}

// NENA-STA-020.2 section 5.3
// NENA-STA-020.2 section 5.4
// NENA-STA-020.2 section 5.5
// NENA-STA-021.1b section 3.5
var Dispositions = []Disposition{
	{Code{"responders_requested", "Responders requested"}, "15"},
	{Code{"transferred", "Transferred to another PSAP or agency"}, "15"},
	{Code{"handled", "Handled by the call taker"}, "05"},
	{Code{"information", "Information or administrative"}, "13"},
	{Code{"duplicate", "Duplicate of another incident"}, "22"},
	{Code{"cancelled", "Cancelled by the caller"}, "10"},
	{Code{"misdial", "Misdial, no emergency"}, "13"},
	{Code{"no_contact", "Caller not reached"}, "13"},
	{Code{"misuse", "Prank or intentional misuse"}, "13"},
	{Code{"test", "Test call"}, "13"},
}

func TypeLabel(code string) (string, bool) {
	for _, c := range IncidentTypes {
		if c.Code == code {
			return c.Label, true
		}
	}

	return "", false
}

func DispositionAPCO(code string) (string, bool) {
	for _, d := range Dispositions {
		if d.Code.Code == code {
			return d.APCO, d.APCO != ""
		}
	}

	return "", false
}

func DispositionLabel(code string) (string, bool) {
	for _, d := range Dispositions {
		if d.Code.Code == code {
			return d.Label, true
		}
	}

	return "", false
}
