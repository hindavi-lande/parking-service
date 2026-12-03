package notify_test

import (
	"context"
	"errors"
	"testing"
	"time"

	api "github.com/twilio/twilio-go/rest/api/v2010"

	"github.com/techverito/parking-service/internal/notify"
)

var _ notify.Notifier = (*notify.TwilioNotifier)(nil)

// fakeTwilioSender records the params it receives and returns the configured
// error, so the notifier is exercised without any network call.
type fakeTwilioSender struct {
	params *api.CreateMessageParams
	err    error
}

func (f *fakeTwilioSender) CreateMessageWithContext(_ context.Context, params *api.CreateMessageParams) error {
	f.params = params
	return f.err
}

// blockingTwilioSender waits for the supplied context so the notifier's
// deadline handling can be asserted without a network call.
type blockingTwilioSender struct {
	calls int
}

func (b *blockingTwilioSender) CreateMessageWithContext(ctx context.Context, _ *api.CreateMessageParams) error {
	b.calls++
	<-ctx.Done()
	return ctx.Err()
}

func fullSettings() notify.TwilioSettings {
	return notify.TwilioSettings{
		AccountSID: "AC00000000000000000000000000000000",
		AuthToken:  "test-auth-token",
		FromNumber: "+15005550006",
	}
}

func TestFromSettingsReturnsTwilioNotifierWhenConfigured(t *testing.T) {
	notifier := notify.FromSettings(fullSettings(), nil)

	if _, ok := notifier.(*notify.TwilioNotifier); !ok {
		t.Fatalf("notifier = %T, want *notify.TwilioNotifier", notifier)
	}
}

func TestFromSettingsFallsBackToLogNotifier(t *testing.T) {
	complete := fullSettings()

	cases := []struct {
		name     string
		settings notify.TwilioSettings
	}{
		{
			name:     "account sid missing",
			settings: notify.TwilioSettings{AuthToken: complete.AuthToken, FromNumber: complete.FromNumber},
		},
		{
			name:     "auth token missing",
			settings: notify.TwilioSettings{AccountSID: complete.AccountSID, FromNumber: complete.FromNumber},
		},
		{
			name:     "from number missing",
			settings: notify.TwilioSettings{AccountSID: complete.AccountSID, AuthToken: complete.AuthToken},
		},
		{
			name:     "nothing set",
			settings: notify.TwilioSettings{},
		},
		{
			name:     "blank values",
			settings: notify.TwilioSettings{AccountSID: " ", AuthToken: "\t", FromNumber: "  "},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			notifier := notify.FromSettings(tc.settings, nil)

			if _, ok := notifier.(*notify.LogNotifier); !ok {
				t.Fatalf("notifier = %T, want *notify.LogNotifier", notifier)
			}
		})
	}
}

func TestTwilioNotifierSendsConfiguredFromAndTo(t *testing.T) {
	sender := &fakeTwilioSender{}
	notifier := notify.NewTwilioNotifier(sender, "+15005550006", nil)

	msg := notify.Message{To: "+14155550123", Body: "Checked in to Central Plaza."}
	if err := notifier.Send(context.Background(), msg); err != nil {
		t.Fatalf("send: %v", err)
	}

	if sender.params == nil {
		t.Fatal("no message params reached the twilio client")
	}
	if got := stringValue(sender.params.To); got != msg.To {
		t.Errorf("to = %q, want %q", got, msg.To)
	}
	if got := stringValue(sender.params.From); got != "+15005550006" {
		t.Errorf("from = %q, want %q", got, "+15005550006")
	}
	if got := stringValue(sender.params.Body); got != msg.Body {
		t.Errorf("body = %q, want %q", got, msg.Body)
	}
}

func TestTwilioNotifierReturnsProviderError(t *testing.T) {
	providerErr := errors.New("twilio rejected the message")
	sender := &fakeTwilioSender{err: providerErr}
	notifier := notify.NewTwilioNotifier(sender, "+15005550006", nil)

	err := notifier.Send(context.Background(), notify.Message{To: "+14155550123", Body: "Checked in."})
	if !errors.Is(err, providerErr) {
		t.Fatalf("error = %v, want the provider error", err)
	}
	if err != providerErr {
		t.Errorf("error = %v, want the provider error unchanged", err)
	}
}

func TestTwilioNotifierHonoursContextDeadline(t *testing.T) {
	sender := &blockingTwilioSender{}
	notifier := notify.NewTwilioNotifier(sender, "+15005550006", nil)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	err := notifier.Send(ctx, notify.Message{To: "+14155550123", Body: "Checked in."})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
	if sender.calls != 1 {
		t.Errorf("send calls = %d, want exactly one attempt", sender.calls)
	}
}

func TestTwilioNotifierSkipsSendWhenContextIsAlreadyDone(t *testing.T) {
	sender := &fakeTwilioSender{}
	notifier := notify.NewTwilioNotifier(sender, "+15005550006", nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := notifier.Send(ctx, notify.Message{To: "+14155550123", Body: "Checked in."})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if sender.params != nil {
		t.Error("the provider was called for an already-canceled context")
	}
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
