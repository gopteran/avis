// Package sdnotify speaks the small part of the systemd notify protocol avis
// needs: READY, STOPPING and the watchdog. Without NOTIFY_SOCKET (running
// outside systemd) everything is a no-op.
package sdnotify

import (
	"context"
	"log/slog"
	"net"
	"strconv"
	"time"
)

// Notifier sends state to the systemd notify socket.
type Notifier struct{ socket string }

// New returns a Notifier for the socket in NOTIFY_SOCKET.
func New(getenv func(string) string) *Notifier { return &Notifier{socket: getenv("NOTIFY_SOCKET")} }

// Send sends one state line such as "READY=1".
func (n *Notifier) Send(state string) error {
	if n == nil || n.socket == "" {
		return nil
	}
	sock := n.socket
	if sock[0] == '@' { // abstract socket
		sock = "\x00" + sock[1:]
	}
	c, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: sock, Net: "unixgram"})
	if err != nil {
		return err
	}
	defer c.Close()
	_, err = c.Write([]byte(state))
	return err
}

// WatchdogInterval is half of WATCHDOG_USEC, or 0 when no watchdog is set.
func WatchdogInterval(getenv func(string) string) time.Duration {
	usec, err := strconv.ParseInt(getenv("WATCHDOG_USEC"), 10, 64)
	if err != nil || usec <= 0 {
		return 0
	}
	return time.Duration(usec) * time.Microsecond / 2
}

// Supervise reports READY once connected() is true and then keeps the
// watchdog fed while the connection is up. A connection that is down is
// tolerated for grace (the client reconnects by itself); after that the
// watchdog is no longer fed and systemd restarts the service. It returns when
// ctx ends.
func Supervise(ctx context.Context, n *Notifier, connected func() bool, interval, grace, poll time.Duration, log *slog.Logger) {
	var (
		ready    bool
		downFrom time.Time
		lastPing time.Time
	)
	t := time.NewTicker(poll)
	defer t.Stop()
	for {
		now := time.Now()
		up := connected()
		switch {
		case up:
			downFrom = time.Time{}
			if !ready {
				if err := n.Send("READY=1"); err != nil {
					log.Error("notify ready", "err", err)
				} else {
					ready = true
					log.Info("ready: connected to Discord")
				}
			}
		case downFrom.IsZero():
			downFrom = now
			if ready {
				log.Warn("lost connection to Discord, waiting for reconnect", "grace", grace)
			}
		}
		healthy := up || (ready && now.Sub(downFrom) < grace)
		if ready && interval > 0 && healthy && now.Sub(lastPing) >= interval {
			if err := n.Send("WATCHDOG=1"); err != nil {
				log.Error("notify watchdog", "err", err)
			}
			lastPing = now
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
