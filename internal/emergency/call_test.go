package emergency

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/ellanetworks/ims/sip"
)

const pidfCircle = `<?xml version="1.0" encoding="UTF-8"?>
<presence xmlns="urn:ietf:params:xml:ns:pidf"
  xmlns:gp="urn:ietf:params:xml:ns:pidf:geopriv10"
  xmlns:gml="http://www.opengis.net/gml"
  xmlns:gs="http://www.opengis.net/pidflo/1.0"
  xmlns:con="urn:ietf:params:xml:ns:geopriv:conf"
  xmlns:ca="urn:ietf:params:xml:ns:pidf:geopriv10:civicAddr"
  entity="pres:alice@ims.example.com">
  <tuple id="network">
    <status>
      <gp:geopriv>
        <gp:location-info>
          <gs:Circle srsName="urn:ogc:def:crs:EPSG::4326">
            <gml:pos>42.5463 -73.2512</gml:pos>
            <gs:radius uom="urn:ogc:def:uom:EPSG::9001">850.24</gs:radius>
          </gs:Circle>
          <con:confidence pdf="normal">90</con:confidence>
        </gp:location-info>
        <gp:usage-rules/>
        <gp:method>Cell</gp:method>
        <gp:provided-by><ProviderInfo>ims.example.com</ProviderInfo></gp:provided-by>
      </gp:geopriv>
    </status>
    <timestamp>2026-12-01T10:00:00Z</timestamp>
  </tuple>
  <tuple id="civic">
    <status>
      <gp:geopriv>
        <gp:location-info>
          <ca:civicAddress xml:lang="en-AU">
            <ca:country>AU</ca:country>
            <ca:A1>NSW</ca:A1>
            <ca:RD>Pacific</ca:RD>
            <ca:HNO>123</ca:HNO>
          </ca:civicAddress>
        </gp:location-info>
        <gp:usage-rules/>
        <gp:method>Manual</gp:method>
      </gp:geopriv>
    </status>
  </tuple>
</presence>`

func invite(t *testing.T, headers string, body string) *sip.Request {
	t.Helper()

	raw := "INVITE urn:service:sos SIP/2.0\r\n" +
		"Via: SIP/2.0/UDP 10.0.0.1:5060;branch=z9hG4bK1\r\n" +
		"Max-Forwards: 70\r\n" +
		"From: <sip:alice@ims.example.com>;tag=1\r\n" +
		"To: <urn:service:sos>\r\n" +
		"Call-ID: c1\r\n" +
		"CSeq: 1 INVITE\r\n" +
		"Contact: <sip:alice@10.0.0.2>\r\n" +
		headers +
		"Content-Length: " + itoa(len(body)) + "\r\n\r\n" + body

	m, err := sip.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}

	return m.(*sip.Request)
}

func itoa(n int) string {
	var b []byte
	for n >= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}

	return string(append([]byte{byte('0' + n)}, b...))
}

func multipart(parts ...[2]string) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString("--b\r\n" + p[0] + "\r\n\r\n" + p[1] + "\r\n")
	}

	b.WriteString("--b--\r\n")

	return b.String()
}

func TestParseCall(t *testing.T) {
	t.Parallel()

	body := multipart(
		[2]string{"Content-Type: application/sdp", "v=0\r\no=- 1 1 IN IP4 10.0.0.2\r\ns=-\r\nc=IN IP4 10.0.0.2\r\nt=0 0\r\nm=audio 4000 RTP/AVP 0"},
		[2]string{"Content-Type: application/pidf+xml\r\nContent-ID: <loc1@ims.example.com>", pidfCircle},
	)

	req := invite(t,
		"P-Asserted-Identity: <sip:+15555550100@ims.example.com;user=phone>, <tel:+15555550100;phone-context=x>\r\n"+
			"Geolocation: <cid:loc1@ims.example.com>, <https://lis.example.com/l/1>;loc-src=lrf.example.com\r\n"+
			"Content-Type: multipart/mixed;boundary=b\r\n", body)

	c, warnings := Parse(req)
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}

	if c.Service != "urn:service:sos" || c.Callback != "+15555550100" || len(c.Locations) != 3 {
		t.Fatalf("call = %+v", c)
	}

	circle := c.Locations[0]
	if circle.Shape.Type != ShapeCircle || circle.Shape.Positions[0].Latitude != 42.5463 || *circle.Shape.Radius != 850.24 ||
		*circle.Confidence != 90 || circle.Method != "Cell" || circle.ProvidedBy != "ims.example.com" || circle.Timestamp == nil {
		t.Fatalf("circle = %+v", circle)
	}

	if civic := c.Locations[1]; civic.Shape != nil || len(civic.Civic) != 4 || civic.Civic[2] != (CivicElement{"RD", "Pacific"}) {
		t.Fatalf("civic = %+v", civic)
	}

	if ref := c.Locations[2]; ref.Reference != "https://lis.example.com/l/1" || ref.LocSrc != "lrf.example.com" {
		t.Fatalf("reference = %+v", ref)
	}
}

func TestParseCallWithoutGeolocation(t *testing.T) {
	t.Parallel()

	req := invite(t, "P-Asserted-Identity: <sip:alice@ims.example.com>\r\nContent-Type: application/pidf+xml\r\n", pidfCircle)

	c, _ := Parse(req)
	if c.Callback != "sip:alice@ims.example.com" || len(c.Locations) != 2 {
		t.Fatalf("call = %+v", c)
	}
}

func TestParseCallTolerates(t *testing.T) {
	t.Parallel()

	req := invite(t, "Geolocation: <cid:missing@x>\r\n", "")

	c, warnings := Parse(req)
	if c.Callback != "" || len(c.Locations) != 0 || len(warnings) != 1 {
		t.Fatalf("call = %+v, warnings %v", c, warnings)
	}
}

func TestParseShapes(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		xml  string
		want func(*Shape) bool
	}{
		"point": {`<gml:Point><gml:pos>-34.407 150.88001 10</gml:pos></gml:Point>`, func(s *Shape) bool {
			return s.Type == ShapePoint && *s.Positions[0].Altitude == 10
		}},
		"polygon": {`<gml:Polygon><gml:exterior><gml:LinearRing><gml:posList>43.311 -73.422 43.111 -73.322 43.111 -73.222 43.311 -73.422</gml:posList></gml:LinearRing></gml:exterior></gml:Polygon>`, func(s *Shape) bool {
			return s.Type == ShapePolygon && len(s.Positions) == 4
		}},
		"ellipse in radians": {`<gs:Ellipse><gml:pos>42.5 -73.2</gml:pos><gs:semiMajorAxis uom="urn:ogc:def:uom:EPSG::9001">1275</gs:semiMajorAxis><gs:semiMinorAxis uom="urn:ogc:def:uom:EPSG::9001">670</gs:semiMinorAxis><gs:orientation uom="urn:ogc:def:uom:EPSG::9101">3.14159265358979</gs:orientation></gs:Ellipse>`, func(s *Shape) bool {
			return *s.SemiMajor == 1275 && math.Round(*s.Orientation) == 180
		}},
		"arc band": {`<gs:ArcBand><gml:pos>-43.5 153</gml:pos><gs:innerRadius uom="urn:ogc:def:uom:EPSG::9001">1661.55</gs:innerRadius><gs:outerRadius uom="urn:ogc:def:uom:EPSG::9001">2215.4</gs:outerRadius><gs:startAngle uom="urn:ogc:def:uom:EPSG::9102">266.25</gs:startAngle><gs:openingAngle uom="urn:ogc:def:uom:EPSG::9102">120</gs:openingAngle></gs:ArcBand>`, func(s *Shape) bool {
			return *s.OuterRadius == 2215.4 && *s.OpeningAngle == 120
		}},
	} {
		doc := `<presence xmlns="urn:ietf:params:xml:ns:pidf" xmlns:gp="urn:ietf:params:xml:ns:pidf:geopriv10" xmlns:gml="http://www.opengis.net/gml" xmlns:gs="http://www.opengis.net/pidflo/1.0" entity="pres:a@b"><tuple id="t"><status><gp:geopriv><gp:location-info>` +
			tc.xml + `</gp:location-info><gp:usage-rules/></gp:geopriv></status></tuple></presence>`

		locs, warnings, err := ParsePIDFLO([]byte(doc))
		if err != nil || len(warnings) != 0 || len(locs) != 1 || !tc.want(locs[0].Shape) {
			t.Errorf("%s: %+v, %v, %v", name, locs, warnings, err)
		}
	}
}

func TestParseShapeErrors(t *testing.T) {
	t.Parallel()

	for name, x := range map[string]string{
		"radius in feet":    `<gs:Circle><gml:pos>1 2</gml:pos><gs:radius uom="feet">3</gs:radius></gs:Circle>`,
		"latitude too high": `<gml:Point><gml:pos>95 2</gml:pos></gml:Point>`,
		"no position":       `<gml:Point></gml:Point>`,
		"unknown shape":     `<gml:LineString><gml:posList>1 2 3 4</gml:posList></gml:LineString>`,
	} {
		doc := `<presence xmlns="urn:ietf:params:xml:ns:pidf" xmlns:gp="urn:ietf:params:xml:ns:pidf:geopriv10" xmlns:gml="http://www.opengis.net/gml" xmlns:gs="http://www.opengis.net/pidflo/1.0" entity="pres:a@b"><tuple id="t"><status><gp:geopriv><gp:location-info>` +
			x + `</gp:location-info><gp:usage-rules/></gp:geopriv></status></tuple></presence>`

		locs, warnings, err := ParsePIDFLO([]byte(doc))
		if err != nil || len(locs) != 0 || len(warnings) != 1 {
			t.Errorf("%s: %+v, %v, %v", name, locs, warnings, err)
		}
	}
}

func FuzzParsePIDFLO(f *testing.F) {
	f.Add([]byte(pidfCircle))
	f.Fuzz(func(_ *testing.T, b []byte) {
		_, _, _ = ParsePIDFLO(b)
	})
}

func geopriv(info, extra string) string {
	return `<presence xmlns="urn:ietf:params:xml:ns:pidf" xmlns:gp="urn:ietf:params:xml:ns:pidf:geopriv10" xmlns:gml="http://www.opengis.net/gml" xmlns:gs="http://www.opengis.net/pidflo/1.0" xmlns:con="urn:ietf:params:xml:ns:geopriv:conf" xmlns:ca="urn:ietf:params:xml:ns:pidf:geopriv10:civicAddr" entity="pres:a@b"><tuple id="t"><status><gp:geopriv><gp:location-info>` +
		info + `</gp:location-info><gp:usage-rules/>` + extra + `</gp:geopriv></status></tuple></presence>`
}

func TestParse3DShapes(t *testing.T) {
	t.Parallel()

	prism := `<gs:Prism srsName="urn:ogc:def:crs:EPSG::4979"><gs:base><gml:Polygon><gml:exterior><gml:LinearRing><gml:posList>
		42.556844 -73.248157 36.6 42.656844 -73.248157 36.6 42.656844 -73.348157 36.6 42.556844 -73.348157 36.6 42.556844 -73.248157 36.6
		</gml:posList></gml:LinearRing></gml:exterior></gml:Polygon></gs:base><gs:height uom="urn:ogc:def:uom:EPSG::9001">2.4</gs:height></gs:Prism>`

	locs, warnings, err := ParsePIDFLO([]byte(geopriv(prism, "")))
	if err != nil || len(warnings) != 0 || len(locs) != 1 {
		t.Fatalf("prism = %+v, %v, %v", locs, warnings, err)
	}

	s := locs[0].Shape
	if len(s.Positions) != 5 || s.Positions[1].Latitude != 42.656844 || *s.Positions[1].Altitude != 36.6 || *s.Height != 2.4 {
		t.Fatalf("prism shape = %+v", s)
	}

	polygon := `<gml:Polygon srsName="urn:ogc:def:crs:EPSG::4979"><gml:exterior><gml:LinearRing><gml:posList>
		43.311 -73.422 10 43.111 -73.322 10 43.111 -73.222 10 43.311 -73.422 10</gml:posList></gml:LinearRing></gml:exterior></gml:Polygon>`

	locs, _, _ = ParsePIDFLO([]byte(geopriv(polygon, "")))
	if len(locs) != 1 || len(locs[0].Shape.Positions) != 4 || locs[0].Shape.Positions[1].Longitude != -73.322 {
		t.Fatalf("3D polygon = %+v", locs)
	}

	mismatch := `<gml:Point srsName="urn:ogc:def:crs:EPSG::4326"><gml:pos>1 2 3</gml:pos></gml:Point>`
	if locs, w, _ := ParsePIDFLO([]byte(geopriv(mismatch, ""))); len(locs) != 0 || len(w) != 1 {
		t.Fatalf("3 coordinates in 2D = %+v, %v", locs, w)
	}
}

func TestParseConfidence(t *testing.T) {
	t.Parallel()

	circle := `<gs:Circle><gml:pos>1 2</gml:pos><gs:radius uom="urn:ogc:def:uom:EPSG::9001">3</gs:radius></gs:Circle>`

	locs, _, _ := ParsePIDFLO([]byte(geopriv(circle+`<con:confidence pdf="normal">67.5</con:confidence>`, "")))
	if len(locs) != 1 || *locs[0].Confidence != 67.5 || locs[0].ConfidenceUnknown {
		t.Fatalf("decimal = %+v", locs)
	}

	locs, _, _ = ParsePIDFLO([]byte(geopriv(circle+`<con:confidence>unknown</con:confidence>`, "")))
	if len(locs) != 1 || locs[0].Confidence != nil || !locs[0].ConfidenceUnknown {
		t.Fatalf("unknown = %+v", locs)
	}
}

func TestParseCivicAndProvider(t *testing.T) {
	t.Parallel()

	civic := `<ca:civicAddress xml:lang="en"><ca:country>CA</ca:country><ca:RD>Main</ca:RD><x:Other xmlns:x="urn:example">1</x:Other></ca:civicAddress>` +
		`<ca:civicAddress xml:lang="fr"><ca:country>CA</ca:country><ca:RD>Principale</ca:RD></ca:civicAddress>`
	provider := `<gp:provided-by><EmergencyCallDataValue><EmergencyCallData.ProviderInfo xmlns="urn:ietf:params:xml:ns:EmergencyCallData:ProviderInfo">` +
		`<DataProviderReference>ref@x</DataProviderReference><DataProviderString>Access Network Examples</DataProviderString>` +
		`</EmergencyCallData.ProviderInfo></EmergencyCallDataValue></gp:provided-by>`

	locs, _, err := ParsePIDFLO([]byte(geopriv(civic, provider)))
	if err != nil || len(locs) != 2 {
		t.Fatalf("civics = %+v, %v", locs, err)
	}

	if locs[0].Lang != "en" || locs[1].Lang != "fr" || locs[1].Civic[1].Value != "Principale" ||
		locs[0].Civic[2].Name != "urn:example:Other" || locs[1].ProvidedBy != "Access Network Examples" {
		t.Fatalf("civics = %+v", locs)
	}
}

func TestParseAngles(t *testing.T) {
	t.Parallel()

	ellipse := `<gs:Ellipse><gml:pos>1 2</gml:pos><gs:semiMajorAxis uom="urn:ogc:def:uom:EPSG::9001">10</gs:semiMajorAxis>` +
		`<gs:semiMinorAxis uom="urn:ogc:def:uom:EPSG::9001">5</gs:semiMinorAxis><gs:orientation uom="urn:ogc:def:uom:EPSG::9102">-30</gs:orientation></gs:Ellipse>`

	if locs, w, _ := ParsePIDFLO([]byte(geopriv(ellipse, ""))); len(locs) != 1 || *locs[0].Shape.Orientation != -30 {
		t.Fatalf("negative orientation = %+v, %v", locs, w)
	}

	underscored := `<gml:Point><gml:pos>1_0 2</gml:pos></gml:Point>`
	if locs, _, _ := ParsePIDFLO([]byte(geopriv(underscored, ""))); len(locs) != 0 {
		t.Fatalf("1_0 accepted: %+v", locs)
	}
}

func TestLocationsReferences(t *testing.T) {
	t.Parallel()

	body := "--o\r\nContent-Type: application/sdp\r\n\r\nv=0\r\n" +
		"--o\r\nContent-Type: multipart/mixed;boundary=i\r\n\r\n" +
		"--i\r\nContent-Type: application/pidf+xml\r\nContent-ID: <loc1@ims.example.com>\r\n\r\n" + pidfCircle + "\r\n" +
		"--i\r\nContent-Type: application/pidf+xml\r\n\r\n" + geopriv(`<gml:Point><gml:pos>3 4</gml:pos></gml:Point>`, "") + "\r\n" +
		"--i--\r\n--o--\r\n"

	req := invite(t, "Geolocation: <cid:loc1%40ims.example.com>;loc-src=192.0.2.1, <cid:loc1@ims.example.com>\r\n"+
		"Content-Type: multipart/mixed;boundary=o\r\n", body)

	locs, warnings := Locations(req)
	if len(warnings) != 0 || len(locs) != 3 || locs[0].LocSrc != "" || locs[2].Shape.Positions[0].Latitude != 3 {
		t.Fatalf("locations = %+v, %v", locs, warnings)
	}
}

func TestIsTest(t *testing.T) {
	t.Parallel()

	for s, want := range map[string]bool{
		"urn:service:test.sos":      true,
		"URN:service:test.sos.fire": true,
		"urn:service:sos.test":      true,
		"urn:service:sos.fire.test": true,
		"urn:service:sos":           false,
		"urn:service:sos.police":    false,
		"tel:911":                   false,
	} {
		if IsTest(s) != want {
			t.Errorf("IsTest(%q) = %v", s, !want)
		}
	}
}

func TestMerge(t *testing.T) {
	t.Parallel()

	a := LocationSource{Reference: "https://a"}
	b := LocationSource{Reference: "https://b"}

	if got := Merge([]LocationSource{a}, []LocationSource{a, b}); len(got) != 2 || got[1].Reference != b.Reference {
		t.Fatalf("Merge = %+v", got)
	}
}

func TestCallback(t *testing.T) {
	for name, tc := range map[string]struct{ pai, want string }{
		"tel":                        {"<tel:+1-555-555-0100>", "+15555550100"},
		"tel with parameters":        {"<tel:+15555550100;cpc=emergency>", "+15555550100"},
		"sip number":                 {"<sip:+15555550100@ims.example.com;user=phone>", "+15555550100"},
		"sip number with parameters": {"<sip:+15555550100;cpc=emergency@ims.example.com;user=phone>", "+15555550100"},
		"sip number escaped":         {"<sip:+15555550100%3Bcpc%3Demergency@ims.example.com;user=phone>", "+15555550100"},
		"tel after sip":              {"<sip:+15555550199@ims.example.com;user=phone>, <tel:+15555550100>", "+15555550100"},
		"sip only":                   {"<sip:alice@ims.example.com>", "sip:alice@ims.example.com"},
		"none":                       {"", ""},
	} {
		h := sip.Header{}
		if tc.pai != "" {
			h.Set("P-Asserted-Identity", tc.pai)
		}

		if got := Callback(h); got != tc.want {
			t.Errorf("%s: Callback = %q, want %q", name, got, tc.want)
		}
	}
}

func TestCallerURIs(t *testing.T) {
	for name, tc := range map[string]struct {
		pai, from string
		want      []string
	}{
		"asserted":  {"<sip:+15555550199@ims.example.com;user=phone>, <tel:+15555550100>", "<sip:x@y>", []string{"sip:+15555550199@ims.example.com;user=phone", "tel:+15555550100"}},
		"from":      {"", "<sip:+15555550100@ims.example.com>;tag=1", []string{"sip:+15555550100@ims.example.com"}},
		"anonymous": {"", "\"Anonymous\" <sip:anonymous@anonymous.invalid>;tag=1", nil},
		"none":      {"", "", nil},
	} {
		h := sip.Header{}
		if tc.pai != "" {
			h.Set("P-Asserted-Identity", tc.pai)
		}

		if tc.from != "" {
			h.Set("From", tc.from)
		}

		if got := CallerURIs(h); !slices.Equal(got, tc.want) {
			t.Errorf("%s: CallerURIs = %q, want %q", name, got, tc.want)
		}
	}
}
