package emergency

import (
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/ims/sip"
)

func TestNewIncidentURN(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	a, b := NewIncidentURN("PSAP.example.org", at), NewIncidentURN("psap.example.org", at.Add(time.Millisecond))

	for _, u := range []string{a, b} {
		if !ValidIncidentURN(u) {
			t.Fatalf("%s is not a valid incident URN", u)
		}

		if !strings.HasSuffix(u, ":psap.example.org") {
			t.Fatalf("%s does not end with the element identifier", u)
		}

		unique := strings.TrimPrefix(strings.TrimSuffix(u, ":psap.example.org"), IncidentPrefix)
		if len(unique) != timeChars+randomChars {
			t.Fatalf("unique string %q has %d characters", unique, len(unique))
		}
	}

	if a == b || a[len(IncidentPrefix):len(IncidentPrefix)+timeChars] >= b[len(IncidentPrefix):len(IncidentPrefix)+timeChars] {
		t.Fatalf("%s and %s do not sort by time", a, b)
	}
}

func TestValidIncidentURN(t *testing.T) {
	t.Parallel()

	for urn, want := range map[string]bool{
		"urn:emergency:uid:incidentid:56f3a91bc2:bcf.at":                     true,
		"URN:Emergency:UID:IncidentID:a56e556d871:bcf.state.pa.us":           true,
		"urn:emergency:uid:incidentid:short:bcf.at":                          false,
		"urn:emergency:uid:incidentid:01234567890123456789012345678901:a.b":  true,
		"urn:emergency:uid:incidentid:012345678901234567890123456789012:a.b": false,
		"urn:emergency:uid:incidentid:56f3a91b-c2:bcf.at":                    false,
		"urn:emergency:uid:incidentid:56f3a91bc2":                            false,
		"urn:emergency:uid:incidentid:56f3a91bc2:-bad.at":                    false,
		"urn:emergency:uid:callid:56f3a91bc2:bcf.at":                         false,
	} {
		if got := ValidIncidentURN(urn); got != want {
			t.Errorf("ValidIncidentURN(%q) = %t, want %t", urn, got, want)
		}
	}
}

func TestValidElementID(t *testing.T) {
	t.Parallel()

	for id, want := range map[string]bool{
		"psap.example.org": true, "psap": false, "psap-1.example.org": true,
		"": false, "psap..org": false, "-psap.org": false, "psap_1.org": false, strings.Repeat("a", 64) + ".org": false,
	} {
		if got := ValidElementID(id) == nil; got != want {
			t.Errorf("ValidElementID(%q) = %t, want %t", id, got, want)
		}
	}
}

func TestIncidentID(t *testing.T) {
	t.Parallel()

	h := sip.Header{}
	h.Add("Call-Info", "<urn:emergency:uid:callid:a56e556d871:bcf.at>;purpose=emergency-CallId")
	h.Add("Call-Info", "<https://adr.example.org/1>;purpose=EmergencyCallData.ProviderInfo, "+
		"<urn:emergency:uid:incidentid:56f3a91bc2:bcf.at>;purpose=emergency-IncidentId")

	if got := IncidentID(h); got != "urn:emergency:uid:incidentid:56f3a91bc2:bcf.at" {
		t.Fatalf("IncidentID = %q", got)
	}

	if got := CallID(h); got != "urn:emergency:uid:callid:a56e556d871:bcf.at" {
		t.Fatalf("CallID = %q", got)
	}

	bad := sip.Header{}
	bad.Add("Call-Info", "<urn:emergency:uid:incidentid:short:bcf.at>;purpose=emergency-IncidentId")

	if got := IncidentID(bad); got != "" {
		t.Fatalf("IncidentID of an invalid URN = %q, want none", got)
	}

	bad.Add("Call-Info", "<urn:emergency:uid:callid:a56e556d871:bcf.at>;purpose=emergency-IncidentId")

	if got := CallID(bad); got != "" {
		t.Fatalf("CallID with another purpose = %q, want none", got)
	}
}

func TestLocalCallURN(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 4, 17, 0, 0, 0, time.UTC)

	got := LocalCallURN("PSAP.example.org", at, 42)
	if !ValidCallURN(got) || !strings.HasSuffix(got, "42:psap.example.org") || got != LocalCallURN("psap.example.org", at, 42) {
		t.Fatalf("LocalCallURN = %q", got)
	}

	if LocalCallURN("psap.example.org", at, 43) == got {
		t.Fatal("two calls have the same identifier")
	}
}
