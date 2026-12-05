package db

import (
	"context"
	"testing"
	"time"
)

// listener_enabled_at moves only when the listener goes from off to on.
func TestListenerEnabledAt_StampedOnSwitchOnOnly(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	uid, err := s.EnsureUser(ctx, "listener-stamp", "", "test")
	if err != nil {
		t.Fatal(err)
	}
	stamp := func() time.Time {
		t.Helper()
		p, err := s.GetAgentProfile(ctx, uid)
		if err != nil {
			t.Fatal(err)
		}
		return p.ListenerEnabledAt
	}
	set := func(on bool) {
		t.Helper()
		time.Sleep(5 * time.Millisecond)
		if err := s.UpdateAgentProfileFields(ctx, uid, AgentProfileUpdate{ListenerEnabled: &on}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.EnsureAgentProfile(ctx, uid); err != nil {
		t.Fatal(err)
	}
	if !stamp().IsZero() {
		t.Fatal("stamped while off")
	}
	set(true)
	first := stamp()
	if first.IsZero() {
		t.Fatal("not stamped on switch on")
	}
	set(true)
	if !stamp().Equal(first) {
		t.Fatal("re-saving a listening profile moved the stamp")
	}
	time.Sleep(5 * time.Millisecond)
	if err := s.UpsertAgentProfile(ctx, AgentProfile{UserID: uid, ListenerEnabled: true}); err != nil {
		t.Fatal(err)
	}
	if !stamp().Equal(first) {
		t.Fatal("upsert of a listening profile moved the stamp")
	}
	set(false)
	set(true)
	if !stamp().After(first) {
		t.Fatal("switching on again did not move the stamp")
	}
	second := stamp()
	set(false)
	time.Sleep(5 * time.Millisecond)
	if err := s.UpsertAgentProfile(ctx, AgentProfile{UserID: uid, ListenerEnabled: true}); err != nil {
		t.Fatal(err)
	}
	if !stamp().After(second) {
		t.Fatal("upsert switching on did not move the stamp")
	}
}
