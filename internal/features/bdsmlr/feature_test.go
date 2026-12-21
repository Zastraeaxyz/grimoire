package bdsmlr

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"

	"grimoire/internal/store"
)

func testStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "grimoire.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() {
		if err := st.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
	})
	return st
}

func TestInviteAllowed(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	f := &Feature{guildID: "guild-1", store: st}

	allowed, next, err := f.inviteAllowed(ctx, "user-1")
	if err != nil {
		t.Fatalf("inviteAllowed: %v", err)
	}
	if !allowed || !next.IsZero() {
		t.Fatalf("fresh user: allowed=%v next=%v", allowed, next)
	}

	if err := st.RecordBDSMLRInvite(ctx, "guild-1", "user-1"); err != nil {
		t.Fatalf("RecordBDSMLRInvite: %v", err)
	}
	allowed, next, err = f.inviteAllowed(ctx, "user-1")
	if err != nil {
		t.Fatalf("inviteAllowed after send: %v", err)
	}
	if allowed {
		t.Fatal("user should be rate limited")
	}
	if window := time.Until(next); window < 23*time.Hour || window > 25*time.Hour {
		t.Fatalf("next window = %v, want about 24 hours", window)
	}

	allowed, _, err = f.inviteAllowed(ctx, "user-2")
	if err != nil {
		t.Fatalf("inviteAllowed(other): %v", err)
	}
	if !allowed {
		t.Fatal("another user should not be rate limited")
	}
}

func TestConfirmationMessage(t *testing.T) {
	member := confirmationMessage("friend@example.com", false)
	if !strings.Contains(member, "friend@example.com") {
		t.Fatal("member message does not show the email")
	}
	if !strings.Contains(member, "24 hours") {
		t.Fatal("member message does not mention the daily limit")
	}
	if !strings.Contains(member, "invitation link") {
		t.Fatal("member message does not explain what happens next")
	}

	admin := confirmationMessage("friend@example.com", true)
	if strings.Contains(admin, "24 hours") {
		t.Fatal("admin message should not mention the member limit")
	}
}

func TestConfirmationComponents(t *testing.T) {
	rows := confirmationComponents("abc123")
	if len(rows) != 1 {
		t.Fatalf("components = %d, want one row", len(rows))
	}
	row, ok := rows[0].(discordgo.ActionsRow)
	if !ok {
		t.Fatalf("row type = %T", rows[0])
	}
	if len(row.Components) != 2 {
		t.Fatalf("buttons = %d, want two", len(row.Components))
	}
}

func TestParseComponentID(t *testing.T) {
	action, token, ok := parseComponentID("bdsmlr:send:abc123")
	if !ok || action != "send" || token != "abc123" {
		t.Fatalf("parseComponentID = %q %q %v", action, token, ok)
	}
	action, token, ok = parseComponentID("bdsmlr:cancel:abc123")
	if !ok || action != "cancel" || token != "abc123" {
		t.Fatalf("parseComponentID = %q %q %v", action, token, ok)
	}
	for _, id := range []string{"", "bdsmlr", "bdsmlr:send", "other:send:abc", "bdsmlr:send:abc:extra"} {
		if _, _, ok := parseComponentID(id); ok {
			t.Errorf("parseComponentID(%q) unexpectedly succeeded", id)
		}
	}
}

func TestNewConfirmationToken(t *testing.T) {
	token, err := newConfirmationToken()
	if err != nil {
		t.Fatalf("newConfirmationToken: %v", err)
	}
	if len(token) != 32 {
		t.Fatalf("token length = %d, want 32", len(token))
	}
	other, err := newConfirmationToken()
	if err != nil {
		t.Fatalf("newConfirmationToken: %v", err)
	}
	if token == other {
		t.Fatal("tokens should be unique")
	}
}

func TestPublicInviteMessage(t *testing.T) {
	message := publicInviteMessage("1234")
	if message != "An invite has been sent to your email <@1234>" {
		t.Fatalf("message = %q", message)
	}
}

func TestQueuedInviteMessage(t *testing.T) {
	message := queuedInviteMessage("friend@example.com")
	if !strings.Contains(message, "friend@example.com") {
		t.Fatal("queued message does not show the email")
	}
	if !strings.Contains(message, "sent automatically") {
		t.Fatal("queued message does not explain the automatic retry")
	}
	if strings.Contains(message, "BDSMLR_SESSION") || strings.Contains(message, "cookie") {
		t.Fatal("queued message exposes developer details")
	}
}

func TestSessionExpiredAlert(t *testing.T) {
	alert := sessionExpiredAlert(1)
	if !strings.Contains(alert, "BDSMLR_SESSION") {
		t.Fatal("alert does not name BDSMLR_SESSION")
	}
	if !strings.Contains(alert, "1 invite request is queued") {
		t.Fatalf("alert = %q, want singular queued count", alert)
	}
	if strings.Contains(alert, "<@") {
		t.Fatal("alert should not mention anyone")
	}

	alert = sessionExpiredAlert(3)
	if !strings.Contains(alert, "3 invite requests are queued") {
		t.Fatalf("alert = %q, want plural queued count", alert)
	}
}

func TestDrainQueuedInvites(t *testing.T) {
	var emailed []string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			emailed = append(emailed, r.PostFormValue("invitee_email"))
			_, _ = io.WriteString(w, successFixture)
			return
		}
		_, _ = io.WriteString(w, sendFormFixture)
	})

	f := newTestFeature(t, handler)
	f.store = testStore(t)
	ctx := context.Background()

	if err := f.store.EnqueueBDSMLRPendingInvite(ctx, "guild-1", "channel-1", "user-1", "first@example.com", false); err != nil {
		t.Fatalf("Enqueue(first): %v", err)
	}
	if err := f.store.EnqueueBDSMLRPendingInvite(ctx, "guild-1", "channel-2", "user-2", "second@example.com", true); err != nil {
		t.Fatalf("Enqueue(second): %v", err)
	}

	var announcements []string
	f.drainQueuedInvites(ctx, func(channelID, content string) {
		announcements = append(announcements, channelID+":"+content)
	})

	if len(emailed) != 2 || emailed[0] != "first@example.com" || emailed[1] != "second@example.com" {
		t.Fatalf("emailed = %v, want both queued addresses in order", emailed)
	}
	count, err := f.store.CountBDSMLRPendingInvites(ctx, "guild-1")
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if count != 0 {
		t.Fatalf("pending count = %d, want 0", count)
	}
	first, err := f.store.LastBDSMLRInvite(ctx, "guild-1", "user-1")
	if err != nil {
		t.Fatalf("LastBDSMLRInvite: %v", err)
	}
	if first.IsZero() {
		t.Fatal("member queued invite was not recorded for the limit")
	}
	second, err := f.store.LastBDSMLRInvite(ctx, "guild-1", "user-2")
	if err != nil {
		t.Fatalf("LastBDSMLRInvite(admin): %v", err)
	}
	if !second.IsZero() {
		t.Fatal("admin queued invite should not consume the member limit")
	}
	if len(announcements) != 2 {
		t.Fatalf("announcements = %v, want two", announcements)
	}
	if announcements[0] != "channel-1:"+publicInviteMessage("user-1") {
		t.Fatalf("first announcement = %q", announcements[0])
	}
	if announcements[1] != "channel-2:"+publicInviteMessage("user-2") {
		t.Fatalf("second announcement = %q", announcements[1])
	}
}

func TestDrainQueuedInvitesStopsOnSessionError(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/wp-login.php?action=bpnoaccess", http.StatusFound)
	})
	f := newTestFeature(t, handler)
	f.store = testStore(t)
	ctx := context.Background()

	if err := f.store.EnqueueBDSMLRPendingInvite(ctx, "guild-1", "channel-1", "user-1", "first@example.com", false); err != nil {
		t.Fatalf("Enqueue(first): %v", err)
	}
	if err := f.store.EnqueueBDSMLRPendingInvite(ctx, "guild-1", "channel-1", "user-2", "second@example.com", false); err != nil {
		t.Fatalf("Enqueue(second): %v", err)
	}

	announced := false
	f.drainQueuedInvites(ctx, func(string, string) { announced = true })

	count, err := f.store.CountBDSMLRPendingInvites(ctx, "guild-1")
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if count != 2 {
		t.Fatalf("pending count = %d, want both invites left queued", count)
	}
	if announced {
		t.Fatal("no invite should be announced when the session is expired")
	}
}

func TestRateLimitMessage(t *testing.T) {
	next := time.Unix(1795649467, 0).UTC()
	message := rateLimitMessage(next)
	if !strings.Contains(message, "<t:1795649467:R>") {
		t.Fatalf("message = %q", message)
	}
	if !strings.Contains(message, "24 hours") {
		t.Fatalf("message = %q", message)
	}
}
