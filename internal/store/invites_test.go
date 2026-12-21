package store

import (
	"context"
	"testing"
	"time"
)

func TestBDSMLRConfirmationLifecycle(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	c := &BDSMLRConfirmation{
		Token:     "token-1",
		GuildID:   "guild-1",
		ChannelID: "channel-1",
		UserID:    "user-1",
		Email:     "friend@example.com",
		ExpiresAt: time.Now().UTC().Add(15 * time.Minute),
	}
	if err := st.CreateBDSMLRConfirmation(ctx, c); err != nil {
		t.Fatalf("CreateBDSMLRConfirmation: %v", err)
	}

	got, err := st.GetBDSMLRConfirmation(ctx, "token-1")
	if err != nil {
		t.Fatalf("GetBDSMLRConfirmation: %v", err)
	}
	if got == nil || got.Email != c.Email || got.UserID != c.UserID || got.ChannelID != c.ChannelID {
		t.Fatalf("confirmation = %+v", got)
	}

	if err := st.DeleteBDSMLRConfirmation(ctx, "token-1"); err != nil {
		t.Fatalf("DeleteBDSMLRConfirmation: %v", err)
	}
	got, err = st.GetBDSMLRConfirmation(ctx, "token-1")
	if err != nil {
		t.Fatalf("GetBDSMLRConfirmation after delete: %v", err)
	}
	if got != nil {
		t.Fatalf("confirmation still present: %+v", got)
	}
}

func TestBDSMLRConfirmationReplaceAndPrune(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	for _, token := range []string{"old", "new"} {
		if err := st.CreateBDSMLRConfirmation(ctx, &BDSMLRConfirmation{
			Token:     token,
			GuildID:   "guild-1",
			UserID:    "user-1",
			Email:     "friend@example.com",
			ExpiresAt: time.Now().UTC().Add(15 * time.Minute),
		}); err != nil {
			t.Fatalf("CreateBDSMLRConfirmation(%s): %v", token, err)
		}
	}

	if err := st.DeleteBDSMLRConfirmationsForUser(ctx, "guild-1", "user-1"); err != nil {
		t.Fatalf("DeleteBDSMLRConfirmationsForUser: %v", err)
	}
	for _, token := range []string{"old", "new"} {
		got, err := st.GetBDSMLRConfirmation(ctx, token)
		if err != nil {
			t.Fatalf("GetBDSMLRConfirmation(%s): %v", token, err)
		}
		if got != nil {
			t.Fatalf("confirmation %s still present", token)
		}
	}

	if err := st.CreateBDSMLRConfirmation(ctx, &BDSMLRConfirmation{
		Token:     "expired",
		GuildID:   "guild-1",
		UserID:    "user-1",
		Email:     "friend@example.com",
		ExpiresAt: time.Now().UTC().Add(-time.Minute),
	}); err != nil {
		t.Fatalf("CreateBDSMLRConfirmation(expired): %v", err)
	}
	if err := st.PruneBDSMLRConfirmations(ctx); err != nil {
		t.Fatalf("PruneBDSMLRConfirmations: %v", err)
	}
	got, err := st.GetBDSMLRConfirmation(ctx, "expired")
	if err != nil {
		t.Fatalf("GetBDSMLRConfirmation(expired): %v", err)
	}
	if got != nil {
		t.Fatalf("expired confirmation still present")
	}
}

func TestClaimBDSMLRConfirmation(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	if err := st.CreateBDSMLRConfirmation(ctx, &BDSMLRConfirmation{
		Token:     "token-1",
		GuildID:   "guild-1",
		ChannelID: "channel-1",
		UserID:    "user-1",
		Email:     "friend@example.com",
		ExpiresAt: time.Now().UTC().Add(15 * time.Minute),
	}); err != nil {
		t.Fatalf("CreateBDSMLRConfirmation: %v", err)
	}

	claimed, err := st.ClaimBDSMLRConfirmation(ctx, "token-1")
	if err != nil {
		t.Fatalf("ClaimBDSMLRConfirmation: %v", err)
	}
	if !claimed {
		t.Fatal("first claim should succeed")
	}
	claimed, err = st.ClaimBDSMLRConfirmation(ctx, "token-1")
	if err != nil {
		t.Fatalf("ClaimBDSMLRConfirmation again: %v", err)
	}
	if claimed {
		t.Fatal("second claim should fail")
	}
}

func TestBDSMLRInviteRateLimit(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	last, err := st.LastBDSMLRInvite(ctx, "guild-1", "user-1")
	if err != nil {
		t.Fatalf("LastBDSMLRInvite: %v", err)
	}
	if !last.IsZero() {
		t.Fatalf("last = %v, want zero", last)
	}

	if err := st.RecordBDSMLRInvite(ctx, "guild-1", "user-1"); err != nil {
		t.Fatalf("RecordBDSMLRInvite: %v", err)
	}
	last, err = st.LastBDSMLRInvite(ctx, "guild-1", "user-1")
	if err != nil {
		t.Fatalf("LastBDSMLRInvite: %v", err)
	}
	if last.IsZero() {
		t.Fatal("expected a recorded invite")
	}
	if time.Since(last) > time.Minute {
		t.Fatalf("recorded invite is stale: %v", last)
	}

	other, err := st.LastBDSMLRInvite(ctx, "guild-1", "user-2")
	if err != nil {
		t.Fatalf("LastBDSMLRInvite(other): %v", err)
	}
	if !other.IsZero() {
		t.Fatalf("other user has an invite: %v", other)
	}
}

func TestBDSMLRPendingInvites(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	if err := st.EnqueueBDSMLRPendingInvite(ctx, "guild-1", "channel-1", "user-1", "first@example.com", false); err != nil {
		t.Fatalf("EnqueueBDSMLRPendingInvite: %v", err)
	}
	if err := st.EnqueueBDSMLRPendingInvite(ctx, "guild-1", "channel-2", "user-2", "second@example.com", true); err != nil {
		t.Fatalf("EnqueueBDSMLRPendingInvite(second): %v", err)
	}
	// The same email in the same guild is queued only once.
	if err := st.EnqueueBDSMLRPendingInvite(ctx, "guild-1", "channel-3", "user-3", "first@example.com", false); err != nil {
		t.Fatalf("EnqueueBDSMLRPendingInvite(duplicate): %v", err)
	}

	count, err := st.CountBDSMLRPendingInvites(ctx, "guild-1")
	if err != nil {
		t.Fatalf("CountBDSMLRPendingInvites: %v", err)
	}
	if count != 2 {
		t.Fatalf("count = %d, want 2", count)
	}

	invites, err := st.ListBDSMLRPendingInvites(ctx, "guild-1")
	if err != nil {
		t.Fatalf("ListBDSMLRPendingInvites: %v", err)
	}
	if len(invites) != 2 {
		t.Fatalf("invites = %d, want 2", len(invites))
	}
	if invites[0].Email != "first@example.com" || invites[0].UserID != "user-1" || invites[0].ChannelID != "channel-1" || invites[0].Admin {
		t.Fatalf("first invite = %+v", invites[0])
	}
	if invites[1].Email != "second@example.com" || !invites[1].Admin {
		t.Fatalf("second invite = %+v", invites[1])
	}
	if invites[0].CreatedAt.IsZero() {
		t.Fatal("expected a creation time")
	}

	if err := st.SetBDSMLRPendingInviteError(ctx, invites[0].ID, "temporary failure"); err != nil {
		t.Fatalf("SetBDSMLRPendingInviteError: %v", err)
	}
	invites, err = st.ListBDSMLRPendingInvites(ctx, "guild-1")
	if err != nil {
		t.Fatalf("ListBDSMLRPendingInvites after error: %v", err)
	}
	if invites[0].LastError != "temporary failure" {
		t.Fatalf("LastError = %q, want temporary failure", invites[0].LastError)
	}

	if err := st.DeleteBDSMLRPendingInvite(ctx, invites[0].ID); err != nil {
		t.Fatalf("DeleteBDSMLRPendingInvite: %v", err)
	}
	count, err = st.CountBDSMLRPendingInvites(ctx, "guild-1")
	if err != nil {
		t.Fatalf("CountBDSMLRPendingInvites after delete: %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}

	other, err := st.CountBDSMLRPendingInvites(ctx, "guild-2")
	if err != nil {
		t.Fatalf("CountBDSMLRPendingInvites(other): %v", err)
	}
	if other != 0 {
		t.Fatalf("other guild count = %d, want 0", other)
	}
}

func TestBDSMLRMethodsNeedNoSettings(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)

	// The invite tables must work on a fresh database, before /welcome setup.
	if err := st.RecordBDSMLRInvite(ctx, "guild-1", "user-1"); err != nil {
		t.Fatalf("RecordBDSMLRInvite: %v", err)
	}
	if err := st.DeleteBDSMLRConfirmation(ctx, "missing"); err != nil {
		t.Fatalf("DeleteBDSMLRConfirmation: %v", err)
	}
	if err := st.DeleteBDSMLRConfirmationsForUser(ctx, "guild-1", "user-1"); err != nil {
		t.Fatalf("DeleteBDSMLRConfirmationsForUser: %v", err)
	}
	if _, err := st.GetBDSMLRConfirmation(ctx, "missing"); err != nil {
		t.Fatalf("GetBDSMLRConfirmation: %v", err)
	}
}
