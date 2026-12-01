package api_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ellanetworks/psap/internal/api"
	"github.com/ellanetworks/psap/internal/esme"
	"github.com/ellanetworks/psap/internal/texts"
	"github.com/ellanetworks/smsc/smpp"
)

func receiveAML(svc *texts.Service, msisdn, body string) {
	svc.Deliver(context.Background(), esme.Origin{SMSC: "ella-smsc", Account: esme.AccountAML}, nil, &smpp.DeliverSM{
		Message: smpp.Message{
			Source: smpp.Address{TON: 1, NPI: 1, Addr: msisdn}, Destination: smpp.Address{Addr: "112"},
			ShortMessage: []byte(body),
		},
	})
}

const amlNoLocation = `A"ML=1;lt=+00.00000;lg=+000.00000;rd=N;top=20131017141935;lc=0;pm=N;si=001010000000001;` +
	`ei=356708041746734;mcc=001;mnc=01;ml=127`

func TestAMLReports(t *testing.T) {
	t.Parallel()

	h, svc := textsHandler(t)

	receiveAML(svc, "15550001", amlNoLocation)
	receiveAML(svc, "15550002", "not AML")

	list := call[api.ListAMLReportsResponse](t, h, http.MethodGet, "/api/v1/aml?msisdn=15550001", "", http.StatusOK)
	if len(list.Items) != 1 {
		t.Fatalf("reports = %+v", list)
	}

	r := list.Items[0]
	if r.Method != "N" || r.Latitude == nil || *r.Latitude != 0 || r.Radius != nil || r.Confidence == nil ||
		r.TimeOfPositioning == nil || r.MSISDN != "15550001" || len(r.Findings) != 0 {
		t.Fatalf("report = %+v", r)
	}

	if got := call[api.AMLReport](t, h, http.MethodGet, "/api/v1/aml/"+strconv.FormatInt(r.ID, 10), "", http.StatusOK); got.ID != r.ID {
		t.Fatalf("report = %+v", got)
	}

	callError(t, h, http.MethodGet, "/api/v1/aml/999", "", http.StatusNotFound)
	callError(t, h, http.MethodGet, "/api/v1/aml/x", "", http.StatusNotFound)

	other := call[api.ListAMLReportsResponse](t, h, http.MethodGet, "/api/v1/aml?after="+strconv.FormatInt(r.ID, 10), "", http.StatusOK)
	if len(other.Items) != 1 || other.Items[0].Findings[0].Rule != "AML-1" || other.Items[0].Findings[0].Citation == "" {
		t.Fatalf("other = %+v", other)
	}

	newest := call[api.ListAMLReportsResponse](t, h, http.MethodGet, "/api/v1/aml?order=desc", "", http.StatusOK)
	if len(newest.Items) != 2 || newest.Items[0].ID != other.Items[0].ID {
		t.Fatalf("newest first = %+v", newest)
	}

	plus := call[api.ListAMLReportsResponse](t, h, http.MethodGet, "/api/v1/aml?msisdn=%2B15550001", "", http.StatusOK)
	if len(plus.Items) != 1 || plus.Items[0].ID != r.ID {
		t.Fatalf("msisdn with + = %+v", plus)
	}

	for _, q := range []string{"after=x", "limit=0", "wait=31", "order=up"} {
		callError(t, h, http.MethodGet, "/api/v1/aml?"+q, "", http.StatusBadRequest)
	}
}

func TestWaitForAMLReport(t *testing.T) {
	t.Parallel()

	h, svc := textsHandler(t)

	go func() {
		time.Sleep(100 * time.Millisecond)
		receiveAML(svc, "15550001", amlNoLocation)
	}()

	list := call[api.ListAMLReportsResponse](t, h, http.MethodGet, "/api/v1/aml?msisdn=15550001&wait=10", "", http.StatusOK)
	if len(list.Items) != 1 || !strings.HasPrefix(list.Items[0].Raw, `A"ML=1`) {
		t.Fatalf("reports = %+v", list)
	}
}
