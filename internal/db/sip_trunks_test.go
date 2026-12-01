package db

import (
	"errors"
	"net/netip"
	"slices"
	"testing"
)

func TestSIPTrunks(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	cidrs := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24"), netip.MustParsePrefix("2001:db8::/32")}

	created, err := d.CreateSIPTrunk(ctx, SIPTrunk{Name: "ims", Enabled: true, InboundCIDRs: cidrs})
	if err != nil || created.ID == 0 {
		t.Fatalf("CreateSIPTrunk = %+v, %v", created, err)
	}

	got, err := d.GetSIPTrunk(ctx, "ims")
	if err != nil || !got.Enabled || !slices.Equal(got.InboundCIDRs, cidrs) || got.CreatedAt.IsZero() {
		t.Fatalf("GetSIPTrunk = %+v, %v", got, err)
	}

	if _, err := d.CreateSIPTrunk(ctx, SIPTrunk{Name: "ims", InboundCIDRs: cidrs}); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate = %v, want ErrDuplicate", err)
	}

	if _, err := d.CreateSIPTrunk(ctx, SIPTrunk{Name: "empty"}); err == nil {
		t.Fatal("a trunk without inbound CIDRs was created")
	}

	got.Enabled, got.InboundCIDRs = false, cidrs[:1]
	if err := d.UpdateSIPTrunk(ctx, got); err != nil {
		t.Fatal(err)
	}

	list, err := d.ListSIPTrunks(ctx)
	if err != nil || len(list) != 1 || list[0].Enabled || len(list[0].InboundCIDRs) != 1 {
		t.Fatalf("ListSIPTrunks = %+v, %v", list, err)
	}

	if err := d.UpdateSIPTrunk(ctx, SIPTrunk{Name: "nope", InboundCIDRs: cidrs}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update unknown = %v", err)
	}

	if err := d.DeleteSIPTrunk(ctx, "ims"); err != nil {
		t.Fatal(err)
	}

	if _, err := d.GetSIPTrunk(ctx, "ims"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete = %v", err)
	}
}
