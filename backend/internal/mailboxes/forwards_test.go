package mailboxes

import (
	"slices"
	"testing"

	"github.com/Rombond/MXMail/backend/internal/store"
)

func TestForwards(t *testing.T) {
	s, mx, ctx := setup(t)
	const alias, info = "hi@example.com", "info@example.com"
	want(t, s.Create(ctx, addr, pw, 50), nil)
	want(t, s.CreateAlias(ctx, alias, addr), nil)
	mx.fwd[info] = []string{"a@other.com"} // made in the MXRoute panel

	list, err := s.Forwards(ctx)
	want(t, err, nil)
	if len(list) != 1 || list[0].Email != info {
		t.Fatalf("%+v", list)
	}
	want(t, s.CreateForward(ctx, info, []string{"b@other.com"}), ErrExists)
	want(t, s.CreateForward(ctx, alias, []string{"b@other.com"}), ErrExists)
	want(t, s.CreateForward(ctx, "x@other.com", []string{"b@other.com"}), ErrInvalidAddress)
	want(t, s.CreateForward(ctx, addr, []string{" b@other.com ", "", "B@other.com"}), nil)
	if !slices.Equal(mx.fwd[addr], []string{"b@other.com"}) {
		t.Fatal(mx.fwd[addr])
	}

	want(t, s.UpdateForward(ctx, info, []string{"b@other.com", "c@other.com"}), nil)
	mx.deny = "bad@other.com"
	want(t, s.UpdateForward(ctx, info, []string{"bad@other.com"}), errDenied)
	if !slices.Equal(mx.fwd[info], []string{"b@other.com", "c@other.com"}) {
		t.Fatal("old destinations not restored", mx.fwd[info])
	}

	// An alias must not be changed behind the local database.
	want(t, s.UpdateForward(ctx, alias, []string{"b@other.com"}), store.ErrNotFound)
	want(t, s.DeleteForward(ctx, alias), store.ErrNotFound)
	want(t, s.DeleteForward(ctx, info), nil)
	if _, ok := mx.fwd[info]; ok {
		t.Fatal("still at MXRoute")
	}
}

func TestDestinations(t *testing.T) {
	for _, bad := range [][]string{nil, {" "}, {"nope"}, {"|/bin/sh"}, {"a@b.com,c@d.com"}, {addr}, {":fail:", "a@b.com"}, {":include:/etc/passwd"}} {
		_, err := destinations(addr, bad)
		want(t, err, ErrDestination)
	}
	for _, ok := range []string{":blackhole:", ":fail:", "a+b@mail.example.org"} {
		_, err := destinations(addr, []string{ok})
		want(t, err, nil)
	}
}
