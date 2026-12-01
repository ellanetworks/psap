package db

import (
	"errors"
	"testing"
	"time"
)

func inbound(msisdn, number, body string) Text {
	return Text{
		Direction: DirectionIn, MSISDN: msisdn, Number: number, SMSC: "smsc", Account: "texts", Encoding: "gsm7",
		Body: body, Status: TextReceived,
	}
}

func outbound(body string, parts int) Text {
	t := Text{
		Direction: DirectionOut, MSISDN: "15550001", Number: "911", SMSC: "smsc", Account: "texts", Encoding: "gsm7",
		Body: body, Status: TextSending,
	}

	for i := range parts {
		t.Parts = append(t.Parts, TextPart{Part: i + 1, Status: TextSending})
	}

	return t
}

func insert(t *testing.T, d *DB, text Text) Text {
	t.Helper()

	out, err := d.InsertText(t.Context(), text)
	if err != nil {
		t.Fatal(err)
	}

	return out
}

func TestTextsAndConversations(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	first := insert(t, d, inbound("15550001", "911", "help"))
	insert(t, d, inbound("15550002", "999", "fire"))
	reply := insert(t, d, outbound("on our way", 1))
	insert(t, d, Text{
		Direction: DirectionIn, MSISDN: "15550003", Number: "112", SMSC: "smsc", Account: "aml", Encoding: "gsm7",
		Body: `A"ML=1`, Status: TextReceived,
	})

	got, err := d.GetText(ctx, reply.ID)
	if err != nil || got.Body != "on our way" || len(got.Parts) != 1 || got.PDUs != "[]" {
		t.Fatalf("GetText = %+v, %v", got, err)
	}

	convs, err := d.ListConversations(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(convs) != 2 || convs[0].MSISDN != "15550001" || convs[0].Number != "911" || convs[0].Texts != 2 ||
		convs[0].LastDirection != DirectionOut || convs[0].LastBody != "on our way" || convs[1].Number != "999" {
		t.Fatalf("conversations = %+v", convs)
	}

	list, err := d.ListTexts(ctx, TextFilter{MSISDN: "15550001"})
	if err != nil || len(list) != 2 || list[0].ID != first.ID || len(list[1].Parts) != 1 {
		t.Fatalf("ListTexts = %+v, %v", list, err)
	}

	list, err = d.ListTexts(ctx, TextFilter{After: first.ID, Direction: DirectionIn, Account: "aml"})
	if err != nil || len(list) != 1 || list[0].MSISDN != "15550003" {
		t.Fatalf("ListTexts after = %+v, %v", list, err)
	}

	latest, err := d.LatestInboundText(ctx, "15550001")
	if err != nil || latest.ID != first.ID {
		t.Fatalf("LatestInboundText = %+v, %v", latest, err)
	}

	if _, err := d.LatestInboundText(ctx, "15550003"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("LatestInboundText of an AML sender = %v, want %v", err, ErrNotFound)
	}

	received, sent, err := d.CountTexts(ctx, time.Now().Add(-time.Hour))
	if err != nil || received != 2 || sent != 1 {
		t.Fatalf("CountTexts = %d, %d, %v", received, sent, err)
	}

	if _, err := d.GetText(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetText of a missing text = %v", err)
	}
}

func status(t *testing.T, d *DB, id int64) string {
	t.Helper()

	got, err := d.GetText(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	return got.Status
}

func TestReplyStatus(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	reply := insert(t, d, outbound("long reply", 2))

	if err := d.UpdateTextPart(ctx, reply.ID, TextPart{Part: 1, MessageID: "41", Status: TextSent}); err != nil {
		t.Fatal(err)
	}

	if got := status(t, d, reply.ID); got != TextSending {
		t.Fatalf("status with one part sent = %s", got)
	}

	if err := d.UpdateTextPart(ctx, reply.ID, TextPart{Part: 2, MessageID: "42", Status: TextSent}); err != nil {
		t.Fatal(err)
	}

	if got := status(t, d, reply.ID); got != TextSent {
		t.Fatalf("status with both parts sent = %s", got)
	}

	if id, err := d.ApplyReceipt(ctx, "smsc", "41", TextDelivered, ""); err != nil || id != reply.ID {
		t.Fatalf("ApplyReceipt = %d, %v", id, err)
	}

	if got := status(t, d, reply.ID); got != TextSent {
		t.Fatalf("status with one part delivered = %s", got)
	}

	if _, err := d.ApplyReceipt(ctx, "smsc", "42", TextDelivered, ""); err != nil {
		t.Fatal(err)
	}

	if got := status(t, d, reply.ID); got != TextDelivered {
		t.Fatalf("status with both parts delivered = %s", got)
	}

	if _, err := d.ApplyReceipt(ctx, "other", "42", TextDelivered, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("receipt from another SMSC = %v, want %v", err, ErrNotFound)
	}

	failed := insert(t, d, outbound("x", 1))
	if err := d.UpdateTextPart(ctx, failed.ID, TextPart{Part: 1, MessageID: "43", Status: TextSent}); err != nil {
		t.Fatal(err)
	}

	if _, err := d.ApplyReceipt(ctx, "smsc", "43", TextFailed, "UNDELIV"); err != nil {
		t.Fatal(err)
	}

	got, err := d.GetText(ctx, failed.ID)
	if err != nil || got.Status != TextFailed || got.Error != "UNDELIV" {
		t.Fatalf("failed reply = %+v, %v", got, err)
	}

	if err := d.UpdateTextPart(ctx, failed.ID, TextPart{Part: 9}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateTextPart of a missing part = %v", err)
	}
}

func TestDeleteTexts(t *testing.T) {
	t.Parallel()

	d := openTestDB(t)
	ctx := t.Context()

	insert(t, d, inbound("15550001", "911", "old"))

	if n, err := d.DeleteTexts(ctx, time.Now().Add(-time.Hour)); err != nil || n != 0 {
		t.Fatalf("DeleteTexts before an hour ago = %d, %v", n, err)
	}

	insert(t, d, outbound("x", 1))

	if n, err := d.DeleteTexts(ctx, time.Time{}); err != nil || n != 2 {
		t.Fatalf("DeleteTexts = %d, %v", n, err)
	}

	if list, err := d.ListTexts(ctx, TextFilter{}); err != nil || len(list) != 0 {
		t.Fatalf("texts after delete = %+v, %v", list, err)
	}
}
