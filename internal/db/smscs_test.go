package db

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func testSMSC(name string) SMSC {
	return SMSC{
		Name: name, Enabled: true, Addresses: []string{"10.0.0.1:2775", "10.0.0.2:2775"},
		Texts: Account{SystemID: "tcc", Password: "secret"},
	}
}

func TestSMSCs(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	created, err := d.CreateSMSC(ctx, testSMSC("smsc"))
	if err != nil {
		t.Fatal(err)
	}

	got, err := d.GetSMSC(ctx, "smsc")
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, created) || got.AML != nil {
		t.Fatalf("GetSMSC = %+v, want %+v", got, created)
	}

	updated := got
	updated.Enabled, updated.Addresses = false, []string{"a:1"}
	updated.Texts = Account{SystemID: "tcc2"}
	updated.AML = &Account{SystemID: "aml", Password: ""}
	updated.TLS = TLS{Enabled: true, ServerName: "smsc", CACertificate: "ca", Certificate: "c", Key: "k", InsecureSkipVerify: true}

	if err := d.UpdateSMSC(ctx, updated); err != nil {
		t.Fatal(err)
	}

	list, err := d.ListSMSCs(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(list) != 1 || !reflect.DeepEqual(list[0], updated) {
		t.Fatalf("ListSMSCs = %+v, want [%+v]", list, updated)
	}

	updated.AML = nil
	if err := d.UpdateSMSC(ctx, updated); err != nil {
		t.Fatal(err)
	}

	if got, err := d.GetSMSC(ctx, "smsc"); err != nil || got.AML != nil {
		t.Fatalf("AML after removal = %+v, %v", got.AML, err)
	}

	if err := d.DeleteSMSC(ctx, "smsc"); err != nil {
		t.Fatal(err)
	}

	if _, err := d.GetSMSC(ctx, "smsc"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetSMSC after delete = %v, want %v", err, ErrNotFound)
	}
}

func TestSMSCErrors(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	if _, err := d.CreateSMSC(ctx, testSMSC("smsc")); err != nil {
		t.Fatal(err)
	}

	if _, err := d.CreateSMSC(ctx, testSMSC("smsc")); !errors.Is(err, ErrDuplicate) {
		t.Errorf("duplicate CreateSMSC = %v, want %v", err, ErrDuplicate)
	}

	if err := d.UpdateSMSC(ctx, testSMSC("none")); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdateSMSC of a missing SMSC = %v, want %v", err, ErrNotFound)
	}

	if err := d.DeleteSMSC(ctx, "none"); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteSMSC of a missing SMSC = %v, want %v", err, ErrNotFound)
	}

	for name, change := range map[string]func(*SMSC){
		"no address":       func(s *SMSC) { s.Addresses = nil },
		"no texts account": func(s *SMSC) { s.Texts.SystemID = "" },
		"empty AML":        func(s *SMSC) { s.AML = &Account{} },
	} {
		s := testSMSC("bad-" + strings.ReplaceAll(name, " ", "-"))
		change(&s)

		if _, err := d.CreateSMSC(ctx, s); !errors.Is(err, ErrConstraintCheck) {
			t.Errorf("%s: CreateSMSC = %v, want %v", name, err, ErrConstraintCheck)
		}
	}
}

func TestSMSCLimit(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)

	for i := range MaxSMSCs {
		if _, err := d.CreateSMSC(t.Context(), testSMSC(fmt.Sprintf("s-%d", i))); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := d.CreateSMSC(t.Context(), testSMSC("one-more")); !errors.Is(err, ErrTooMany) {
		t.Fatalf("CreateSMSC over the limit = %v, want %v", err, ErrTooMany)
	}
}
