package main

import (
	"os"
	"sync"
	"time"

	"github.com/getsentry/sentry-go"

	"github.com/Autumn-27/artex/server"
)

// Error reports to a Sentry server, off unless SENTRY_DSN is set.
//
// Every log line of level error (the same lines the /logs page marks red,
// credentials already masked by the sink) becomes one Sentry event, and a panic
// of the panel itself is reported before it exits. The same line (tag and text)
// is sent at most once an hour, so a loop failing every few seconds makes one
// event an hour. SENTRY_ENVIRONMENT names the environment (default production);
// the release is the build version.

const sentryEvery = time.Hour
const sentryRemembered = 500

type sentryLimiter struct {
	mu   sync.Mutex
	sent map[string]time.Time
	now  func() time.Time
}

// due reports whether key was not sent within the hour, and remembers it.
func (l *sentryLimiter) due(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	for k, at := range l.sent {
		if t.Sub(at) >= sentryEvery {
			delete(l.sent, k)
		}
	}
	if _, ok := l.sent[key]; ok || len(l.sent) >= sentryRemembered {
		return false
	}
	l.sent[key] = t
	return true
}

// sentryEventFor turns one error log line into an event.
func sentryEventFor(l server.LogLine) *sentry.Event {
	ev := sentry.NewEvent()
	ev.Level = sentry.LevelError
	ev.Message = l.Text
	ev.Logger = "artex"
	if l.Tag != "" {
		ev.Tags = map[string]string{"log_tag": l.Tag}
	}
	ev.Fingerprint = []string{l.Tag, l.Text}
	return ev
}

// setupSentry starts the client when SENTRY_DSN is set and hooks the log sink.
// It returns a flush to defer, a no-op when reporting is off.
func setupSentry() func() {
	dsn := os.Getenv("SENTRY_DSN")
	if dsn == "" {
		return func() {}
	}
	env := os.Getenv("SENTRY_ENVIRONMENT")
	if env == "" {
		env = "production"
	}
	if err := sentry.Init(sentry.ClientOptions{
		Dsn:              dsn,
		Environment:      env,
		Release:          "artex@" + version,
		AttachStacktrace: false,
		// Traces stay in SigNoz; errors only here.
		EnableTracing: false,
	}); err != nil {
		// Not through log: the sink would hand this line back to Sentry.
		_, _ = os.Stderr.WriteString("[sentry] not started: " + err.Error() + "\n")
		return func() {}
	}
	lim := &sentryLimiter{sent: map[string]time.Time{}, now: time.Now}
	server.OnErrorLine = func(l server.LogLine) {
		if lim.due(l.Tag + "|" + l.Text) {
			sentry.CaptureEvent(sentryEventFor(l))
		}
	}
	return func() { sentry.Flush(3 * time.Second) }
}
