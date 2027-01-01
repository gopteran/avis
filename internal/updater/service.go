package updater

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Service controls the avis service.
type Service interface {
	// Restart restarts the service and returns once it reports ready (the
	// unit is Type=notify, so systemctl waits for that) or fails.
	Restart(ctx context.Context) error
	// Stable returns an error unless the service stays active for d.
	Stable(ctx context.Context, d time.Duration) error
}

// Systemd drives a unit with systemctl.
type Systemd struct{ Unit string }

func (s Systemd) Restart(ctx context.Context) error {
	out, err := exec.CommandContext(ctx, "systemctl", "restart", s.Unit).CombinedOutput() // #nosec G204 -- unit name is operator configuration
	if err != nil {
		return fmt.Errorf("systemctl restart %s: %w: %s", s.Unit, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (s Systemd) Stable(ctx context.Context, d time.Duration) error {
	deadline := time.Now().Add(d)
	for {
		out, _ := exec.CommandContext(ctx, "systemctl", "is-active", s.Unit).Output() // #nosec G204 -- see above
		if st := strings.TrimSpace(string(out)); st != "active" {
			return fmt.Errorf("service is %q, want active", st)
		}
		if !time.Now().Before(deadline) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}
