package store

import (
	"errors"
	"testing"
)

func TestFlexStore(t *testing.T) {
	s := open(t)
	c, err := s.AddFlex("tok123456", "777")
	if err != nil {
		t.Fatal(err)
	}
	if c.TokenHint != "••••3456" {
		t.Errorf("hint %q", c.TokenHint)
	}
	if _, err := s.AddFlex("t", "abc"); !errors.Is(err, ErrBadFlex) {
		t.Errorf("bad query id: %v", err)
	}
	// empty token keeps the stored one
	if _, err := s.UpdateFlex(c.ID, "", "888", nil); err != nil {
		t.Fatal(err)
	}
	auths, err := s.FlexAuths()
	if err != nil || len(auths) != 1 || auths[0].Token != "tok123456" ||
		auths[0].QueryID != "888" {
		t.Fatalf("auths %+v err %v", auths, err)
	}
	if err := s.QueueFlex(c.ID); err != nil {
		t.Fatal(err)
	}
	c2, _ := s.flexConfig(c.ID)
	if c2.LastStatus != "queued" {
		t.Errorf("status %q", c2.LastStatus)
	}
	off := false
	if _, err := s.UpdateFlex(c.ID, "", "", &off); err != nil {
		t.Fatal(err)
	}
	if as, _ := s.FlexAuths(); len(as) != 0 {
		t.Error("disabled row must not reach the puller")
	}
	if err := s.DeleteFlex(c.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListFlex(); len(list) != 0 {
		t.Errorf("list %+v", list)
	}
	if err := s.QueueFlex(c.ID); !errors.Is(err, ErrNoFlex) {
		t.Errorf("queue after delete: %v", err)
	}
}
