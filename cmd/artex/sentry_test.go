package main

import (
	"testing"
	"time"

	"github.com/Autumn-27/artex/server"
)

func TestSentryLimiterOncePerHour(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	l := &sentryLimiter{sent: map[string]time.Time{}, now: func() time.Time { return now }}
	if !l.due("a") || l.due("a") || !l.due("b") {
		t.Fatal("the same key must be due once within the hour, another key at once")
	}
	now = now.Add(sentryEvery)
	if !l.due("a") {
		t.Fatal("an hour later the key is due again")
	}
}

func TestSentryEventForLine(t *testing.T) {
	ev := sentryEventFor(server.LogLine{Level: "error", Tag: "pg", Text: "[pg] connect failed"})
	if ev.Message != "[pg] connect failed" || ev.Tags["log_tag"] != "pg" || ev.Level != "error" {
		t.Fatalf("unexpected event: %+v", ev)
	}
}

func TestSetupSentryOffWithoutDSN(t *testing.T) {
	t.Setenv("SENTRY_DSN", "")
	server.OnErrorLine = nil
	setupSentry()()
	if server.OnErrorLine != nil {
		t.Fatal("no DSN: the log sink must not be hooked")
	}
}
