package texts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ellanetworks/psap/internal/aml"
	"github.com/ellanetworks/psap/internal/db"
	"github.com/ellanetworks/psap/internal/emergency"
	"github.com/ellanetworks/psap/internal/esme"
	"github.com/ellanetworks/psap/internal/sms"
	"github.com/ellanetworks/smsc/smpp"
	"github.com/prometheus/client_golang/prometheus"
)

const (
	reassemblyTimeout  = 2 * time.Minute
	missingPart        = "�"
	esmTypeMask        = 0x3c
	esmDeliveryReceipt = 0x04
	tonInternational   = 1
	tonUnknown         = 0
	npiISDN            = 1
)

var (
	ErrNoSMSC   = errors.New("no SMSC to send through")
	ErrNoSource = errors.New("no number to send from")
	ErrEmpty    = errors.New("the text is empty")
)

type Store interface {
	InsertText(ctx context.Context, t db.Text, urns ...string) (db.Text, error)
	UpdateTextPart(ctx context.Context, id int64, p db.TextPart) error
	ApplyReceipt(ctx context.Context, smsc, messageID, status, reason string) (int64, error)
	InsertAMLReport(ctx context.Context, r db.AMLReport) (db.AMLReport, error)
	LatestInboundText(ctx context.Context, msisdn string) (db.Text, error)
	ListAMLReports(ctx context.Context, f db.AMLFilter) ([]db.AMLReport, error)
	GetIncidentTrunk(ctx context.Context, id int64) (db.IncidentTrunk, error)
	GetText(ctx context.Context, id int64) (db.Text, error)
	ListSMSCs(ctx context.Context) ([]db.SMSC, error)
}

type Sender interface {
	Submit(ctx context.Context, o esme.Origin, sm *smpp.SubmitSM) (string, error)
	Sessions(smsc string) ([]esme.Session, bool)
}

type Config struct {
	ElementID string
	Store     Store
	Sender    Sender
	Notifier  *Notifier
	Now       func() time.Time
	Logger    *slog.Logger
}

type Service struct {
	cfg         Config
	total       *prometheus.CounterVec
	amlReports  *prometheus.CounterVec
	amlFindings *prometheus.CounterVec

	mu      sync.Mutex
	pending map[partKey]*partial
	ref     uint8
}

type partKey struct {
	smsc, account, msisdn string
	reference             uint16
	total                 uint8
}

type partial struct {
	first time.Time
	parts map[uint8]received
}

type received struct {
	text   db.Text
	pdu    PDU
	aml    bool
	binary []byte
}

type amlSource struct {
	aml      bool
	encoding string
}

func New(cfg Config) *Service {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}

	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	if cfg.Notifier == nil {
		cfg.Notifier = NewNotifier()
	}

	return &Service{
		cfg: cfg,
		total: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ellapsap_texts_total",
			Help: "Texts received and sent, by SMSC and direction (in, out). A concatenated text counts once.",
		}, []string{"smsc", "direction"}),
		amlReports: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ellapsap_aml_reports_total",
			Help: "AML reports received, by SMSC and positioning method (G, W, C, N, other, or empty when missing).",
		}, []string{"smsc", "method"}),
		amlFindings: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ellapsap_aml_findings_total",
			Help: "Findings on AML reports, by rule and severity.",
		}, []string{"rule", "severity"}),
		pending: map[partKey]*partial{},
	}
}

func (s *Service) Collectors() []prometheus.Collector {
	return []prometheus.Collector{s.total, s.amlReports, s.amlFindings}
}

func (s *Service) Notifier() *Notifier {
	return s.cfg.Notifier
}

// SMPP 3.4 section 4.6.1
// SMPP 3.4 section 5.2.12
func (s *Service) Deliver(ctx context.Context, o esme.Origin, sess *smpp.Session, d *smpp.DeliverSM) smpp.Response {
	ok := smpp.Response{Status: smpp.StatusOK, PDU: &smpp.DeliverSMResp{}}

	peer := ""
	if sess != nil {
		peer = sess.RemoteAddr().String()
	}

	if d.ESMClass&esmTypeMask == esmDeliveryReceipt {
		s.receipt(ctx, o, d)

		return ok
	}

	pdu := pduOf("deliver_sm", d.Message, peer)

	userData := d.ShortMessage
	if len(userData) == 0 {
		userData = d.Options.MessagePayload
	}

	t := db.Text{
		Direction: db.DirectionIn, Number: strings.TrimPrefix(d.Source.Addr, "+"), EmergencyNumber: d.Destination.Addr, SMSC: o.SMSC,
		Status: db.TextReceived,
	}

	if t.Number == "" {
		return smpp.Response{Status: smpp.StatusInvSrcAdr}
	}

	m, err := sms.Decode(d.DataCoding, d.ESMClass, userData)
	if err != nil {
		t.Encoding, t.Error = string(sms.EncodingBinary), err.Error()
	} else {
		t.Encoding, t.Body = string(m.Encoding), m.Text
	}

	var binary []byte
	if o.Account == esme.AccountAML && t.Encoding == string(sms.EncodingBinary) && err == nil {
		binary = m.Body
	}

	if c := concatenation(m, d.Options); c != nil && c.Total > 1 {
		s.part(ctx, o, received{text: t, pdu: pdu, aml: o.Account == esme.AccountAML, binary: binary}, c)

		return ok
	}

	src := amlSource{aml: o.Account == esme.AccountAML, encoding: aml.EncodingText}
	if binary != nil {
		t.Body, src.encoding = aml.Unpack(binary)
	}

	s.store(ctx, t, []PDU{pdu}, 1, src)

	return ok
}

// SMPP 3.4 section 5.3.2.22
// SMPP 3.4 section 5.3.2.23
// SMPP 3.4 section 5.3.2.24
func concatenation(m sms.Message, o smpp.Options) *sms.Concatenation {
	if m.Header.Concatenation != nil {
		return m.Header.Concatenation
	}

	if o.SarMsgRefNum == nil || o.SarTotalSegments == nil || o.SarSegmentSeqnum == nil {
		return nil
	}

	c := &sms.Concatenation{Reference: *o.SarMsgRefNum, Total: *o.SarTotalSegments, Part: *o.SarSegmentSeqnum}
	if c.Total == 0 || c.Part == 0 || c.Part > c.Total {
		return nil
	}

	return c
}

// TS 23.040 clause 9.2.3.24.1
func (s *Service) part(ctx context.Context, o esme.Origin, r received, c *sms.Concatenation) {
	key := partKey{smsc: o.SMSC, account: o.Account, msisdn: r.text.Number, reference: c.Reference, total: c.Total}

	s.mu.Lock()

	p, ok := s.pending[key]
	if !ok {
		p = &partial{first: s.cfg.Now(), parts: map[uint8]received{}}
		s.pending[key] = p
	}

	p.parts[c.Part] = r

	var complete *partial
	if len(p.parts) == int(c.Total) {
		complete = p

		delete(s.pending, key)
	}

	s.mu.Unlock()

	if complete != nil {
		s.assemble(ctx, complete, c.Total, db.TextReceived)
	}
}

func (s *Service) assemble(ctx context.Context, p *partial, total uint8, status string) {
	var (
		body   strings.Builder
		binary []byte
		pdus   []PDU
		first  *received
	)

	for i := uint8(1); i <= total; i++ {
		r, ok := p.parts[i]
		if !ok {
			body.WriteString(missingPart)
			continue
		}

		if first == nil {
			first = &r
		}

		body.WriteString(r.text.Body)
		binary = append(binary, r.binary...)
		pdus = append(pdus, r.pdu)
	}

	t := first.text
	t.Body, t.Status = body.String(), status

	src := amlSource{aml: first.aml, encoding: aml.EncodingText}
	if first.binary != nil && status == db.TextReceived {
		t.Body, src.encoding = aml.Unpack(binary)
	}

	s.store(ctx, t, pdus, int(total), src)
}

// TS 23.040 clause 9.2.3.24.1
func (s *Service) Expire(ctx context.Context) {
	now := s.cfg.Now()

	type expired struct {
		p     *partial
		total uint8
	}

	var out []expired

	s.mu.Lock()
	for k, p := range s.pending {
		if now.Sub(p.first) >= reassemblyTimeout {
			out = append(out, expired{p: p, total: k.total})
			delete(s.pending, k)
		}
	}
	s.mu.Unlock()

	for _, e := range out {
		s.assemble(ctx, e.p, e.total, db.TextIncomplete)
	}
}

func (s *Service) store(ctx context.Context, t db.Text, pdus []PDU, parts int, src amlSource) {
	if src.aml {
		if t.Status == db.TextReceived {
			s.storeAML(ctx, t, src)
		}

		return
	}

	t.PDUs = encodePDUs(pdus)

	stored, err := s.cfg.Store.InsertText(ctx, t, s.incidentURN())
	if err != nil {
		s.cfg.Logger.ErrorContext(ctx, "failed to store a text", slog.Any("error", err))
		return
	}

	s.total.WithLabelValues(t.SMSC, db.DirectionIn).Inc()
	s.cfg.Logger.InfoContext(ctx, "text received", slog.Int64("id", stored.ID), slog.Int64("incident", stored.IncidentID),
		slog.String("smsc", t.SMSC),
		slog.String("number", t.EmergencyNumber), slog.Int("parts", parts),
		slog.String("encoding", t.Encoding), slog.String("status", t.Status))

	s.cfg.Notifier.Notify()
}

// ETSI TS 103 625 clause 5.3
// ETSI TS 103 625 Annex A
func (s *Service) storeAML(ctx context.Context, t db.Text, src amlSource) {
	r := aml.Parse(t.Body, src.encoding)
	findings := aml.Check(r)

	b, err := json.Marshal(findings)
	if err != nil {
		b = []byte("[]")
	}

	if _, err := s.cfg.Store.InsertAMLReport(ctx, db.AMLReport{
		MSISDN: t.Number, SMSC: t.SMSC, Raw: r.Raw, Encoding: r.Encoding, Version: r.Version,
		Latitude: r.Latitude, Longitude: r.Longitude, Radius: r.Radius, TimeOfPositioning: r.TimeOfPositioning,
		Confidence: r.Confidence, Method: r.Method, IMSI: r.IMSI, IMEI: r.IMEI, MCC: r.MCC, MNC: r.MNC,
		Findings: string(b),
	}); err != nil {
		s.cfg.Logger.ErrorContext(ctx, "failed to store an AML report", slog.Any("error", err))
		return
	}

	method := r.Method
	if method != "" && !slices.Contains([]string{aml.MethodGNSS, aml.MethodWiFi, aml.MethodCell, aml.MethodNone}, method) {
		method = "other"
	}

	s.amlReports.WithLabelValues(t.SMSC, method).Inc()

	errs := 0

	for _, f := range findings {
		s.amlFindings.WithLabelValues(f.Rule, f.Severity).Inc()

		if f.Severity == aml.SeverityError {
			errs++
		}
	}

	s.cfg.Logger.InfoContext(ctx, "AML report received", slog.String("smsc", t.SMSC),
		slog.String("method", r.Method), slog.Int("findings", len(findings)), slog.Int("errors", errs))
}

var (
	receiptID   = regexp.MustCompile(`\bid:(\S+)`)
	receiptStat = regexp.MustCompile(`\bstat:(\S+)`)
)

// SMPP 3.4 section 2.11
// SMPP 3.4 section 5.3.2.12
// SMPP 3.4 section 5.3.2.35
// SMPP 3.4 Appendix B
func (s *Service) receipt(ctx context.Context, o esme.Origin, d *smpp.DeliverSM) {
	text := string(d.ShortMessage)

	var id string
	if d.Options.ReceiptedMessageID != nil {
		id = *d.Options.ReceiptedMessageID
	} else if m := receiptID.FindStringSubmatch(text); m != nil {
		id = m[1]
	}

	state := ""
	if d.Options.MessageState != nil {
		state = d.Options.MessageState.String()
	} else if m := receiptStat.FindStringSubmatch(text); m != nil {
		state = m[1]
	}

	status, reason := db.TextFailed, state

	switch state {
	case "DELIVERED", "DELIVRD":
		status, reason = db.TextDelivered, ""
	case "ENROUTE", "ACCEPTED", "ACCEPTD":
		return
	}

	if id == "" {
		s.cfg.Logger.WarnContext(ctx, "delivery receipt without a message ID", slog.String("smsc", o.SMSC))
		return
	}

	if _, err := s.cfg.Store.ApplyReceipt(ctx, o.SMSC, id, status, reason); err != nil {
		if !errors.Is(err, db.ErrNotFound) {
			s.cfg.Logger.ErrorContext(ctx, "failed to apply a delivery receipt", slog.Any("error", err))
		}

		return
	}

	s.cfg.Notifier.Notify()
}

type Send struct {
	IncidentID int64
	To         string
	From       string
	SMSC       string
	Text       string
}

// SMPP 3.4 section 4.4.1
// SMPP 3.4 section 5.2.17
func (s *Service) Send(ctx context.Context, req Send) (db.Text, error) {
	req.To = strings.TrimPrefix(req.To, "+")

	if req.Text == "" {
		return db.Text{}, ErrEmpty
	}

	if req.From == "" || req.SMSC == "" {
		latest, err := s.cfg.Store.LatestInboundText(ctx, req.To)
		if err != nil && !errors.Is(err, db.ErrNotFound) {
			return db.Text{}, err
		}

		if req.From == "" {
			req.From = latest.EmergencyNumber
		}

		if req.SMSC == "" {
			req.SMSC = latest.SMSC
		}
	}

	if req.From == "" && req.IncidentID != 0 {
		trunk, err := s.cfg.Store.GetIncidentTrunk(ctx, req.IncidentID)
		if err != nil {
			return db.Text{}, err
		}

		req.From = strings.TrimPrefix(trunk.CallbackNumber, "+")
	}

	if req.From == "" {
		return db.Text{}, ErrNoSource
	}

	if req.SMSC == "" {
		smsc, err := s.smscFor(ctx, req.To, req.IncidentID)
		if err != nil {
			return db.Text{}, err
		}

		req.SMSC = smsc
	}

	s.mu.Lock()
	s.ref++
	ref := s.ref
	s.mu.Unlock()

	parts, encoding, err := sms.Encode(req.Text, ref)
	if err != nil {
		return db.Text{}, err
	}

	msgs := make([]smpp.Message, len(parts))
	t := db.Text{
		IncidentID: req.IncidentID, Direction: db.DirectionOut, Number: req.To, EmergencyNumber: req.From, SMSC: req.SMSC,
		Encoding: string(encoding), Body: req.Text, Status: db.TextSending,
	}
	pdus := make([]PDU, len(parts))

	for i, p := range parts {
		msgs[i] = smpp.Message{
			Source:             smpp.Address{TON: tonUnknown, NPI: npiISDN, Addr: req.From},
			Destination:        smpp.Address{TON: tonInternational, NPI: npiISDN, Addr: req.To},
			ESMClass:           p.ESMClass,
			RegisteredDelivery: 1,
			DataCoding:         p.DataCoding,
			ShortMessage:       p.ShortMessage,
		}
		pdus[i] = pduOf("submit_sm", msgs[i], "")
		t.Parts = append(t.Parts, db.TextPart{Part: i + 1, Status: db.TextSending})
	}

	t.PDUs = encodePDUs(pdus)

	stored, err := s.cfg.Store.InsertText(ctx, t, s.incidentURN())
	if err != nil {
		return db.Text{}, err
	}

	s.total.WithLabelValues(req.SMSC, db.DirectionOut).Inc()
	s.cfg.Notifier.Notify()

	for i, m := range msgs {
		part := db.TextPart{Part: i + 1, Status: db.TextSent}

		id, err := s.cfg.Sender.Submit(ctx, esme.Origin{SMSC: req.SMSC, Account: esme.AccountTexts}, &smpp.SubmitSM{Message: m})
		if err != nil {
			part.Status, part.Error = db.TextFailed, err.Error()
		}

		part.MessageID = id

		if err := s.cfg.Store.UpdateTextPart(context.WithoutCancel(ctx), stored.ID, part); err != nil {
			return db.Text{}, fmt.Errorf("record the part: %w", err)
		}
	}

	s.cfg.Logger.InfoContext(ctx, "text sent", slog.Int64("id", stored.ID), slog.String("smsc", req.SMSC),
		slog.String("number", req.From), slog.Int("parts", len(parts)), slog.String("encoding", string(encoding)))
	s.cfg.Notifier.Notify()

	return s.cfg.Store.GetText(context.WithoutCancel(ctx), stored.ID)
}

func (s *Service) incidentURN() string {
	return emergency.NewIncidentURN(s.cfg.ElementID, s.cfg.Now())
}

func (s *Service) smscFor(ctx context.Context, msisdn string, incident int64) (string, error) {
	reports, err := s.cfg.Store.ListAMLReports(ctx, db.AMLFilter{MSISDN: msisdn, Newest: true, Limit: 1})
	if err != nil {
		return "", err
	}

	if len(reports) == 1 && reports[0].SMSC != "" {
		return reports[0].SMSC, nil
	}

	if incident != 0 {
		trunk, err := s.cfg.Store.GetIncidentTrunk(ctx, incident)
		if err != nil || trunk.SMSC != "" {
			return trunk.SMSC, err
		}
	}

	smscs, err := s.cfg.Store.ListSMSCs(ctx)
	if err != nil {
		return "", err
	}

	smscs = slices.DeleteFunc(smscs, func(c db.SMSC) bool { return !c.Enabled || !s.connected(c.Name) })
	if len(smscs) != 1 {
		return "", ErrNoSMSC
	}

	return smscs[0].Name, nil
}

func (s *Service) connected(smsc string) bool {
	sessions, _ := s.cfg.Sender.Sessions(smsc)

	return slices.ContainsFunc(sessions, func(x esme.Session) bool {
		return x.Account == esme.AccountTexts && x.Status == esme.StatusBound
	})
}
