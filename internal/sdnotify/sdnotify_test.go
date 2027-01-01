package sdnotify

import (
	"context"
	"io"
	"log/slog"
	"net"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func listen(t *testing.T) (string, chan string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "notify")
	c, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	msgs := make(chan string, 100)
	go func() {
		buf := make([]byte, 64)
		for {
			n, err := c.Read(buf)
			if err != nil {
				return
			}
			msgs <- string(buf[:n])
		}
	}()
	return path, msgs
}

func count(msgs chan string, want string) int {
	n := 0
	for {
		select {
		case m := <-msgs:
			if m == want {
				n++
			}
		default:
			return n
		}
	}
}

func TestNoSocketIsNoop(t *testing.T) {
	if err := New(func(string) string { return "" }).Send("READY=1"); err != nil {
		t.Fatal(err)
	}
}

func TestWatchdogInterval(t *testing.T) {
	env := func(k string) string {
		if k == "WATCHDOG_USEC" {
			return "60000000"
		}
		return ""
	}
	if got := WatchdogInterval(env); got != 30*time.Second {
		t.Fatalf("got %v", got)
	}
	if got := WatchdogInterval(func(string) string { return "" }); got != 0 {
		t.Fatalf("got %v", got)
	}
}

func run(t *testing.T, connected func() bool, grace, d time.Duration) chan string {
	t.Helper()
	path, msgs := listen(t)
	n := New(func(string) string { return path })
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	Supervise(ctx, n, connected, 20*time.Millisecond, grace, 5*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return msgs
}

func TestReadyOnlyWhenConnected(t *testing.T) {
	msgs := run(t, func() bool { return false }, time.Minute, 100*time.Millisecond)
	if n := count(msgs, "READY=1") + count(msgs, "WATCHDOG=1"); n != 0 {
		t.Fatalf("sent %d messages while never connected", n)
	}
	msgs = run(t, func() bool { return true }, time.Minute, 100*time.Millisecond)
	if count(msgs, "READY=1") != 1 {
		t.Fatal("want exactly one READY=1")
	}
}

func TestWatchdogStopsAfterGrace(t *testing.T) {
	var up atomic.Bool
	up.Store(true)
	path, msgs := listen(t)
	n := New(func(string) string { return path })
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	go func() { time.Sleep(100 * time.Millisecond); up.Store(false) }()
	Supervise(ctx, n, up.Load, 20*time.Millisecond, 100*time.Millisecond, 5*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	// Count pings after the grace period (100ms down + 100ms grace = ~200ms).
	var late int
	for len(msgs) > 0 {
		m := <-msgs
		if strings.HasPrefix(m, "WATCHDOG") {
			late++
		}
	}
	// 400ms at 20ms interval would be ~20 pings; with a stop at ~200ms it is well under.
	if late == 0 || late > 14 {
		t.Fatalf("got %d pings, want some but stopped after grace", late)
	}
}

func TestShortOutageKeepsPinging(t *testing.T) {
	var up atomic.Bool
	up.Store(true)
	go func() {
		time.Sleep(50 * time.Millisecond)
		up.Store(false)
		time.Sleep(60 * time.Millisecond)
		up.Store(true)
	}()
	msgs := run(t, up.Load, 500*time.Millisecond, 300*time.Millisecond)
	if n := count(msgs, "WATCHDOG=1"); n < 10 {
		t.Fatalf("only %d pings, a short outage must not stop the watchdog", n)
	}
}
