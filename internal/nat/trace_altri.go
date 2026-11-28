//go:build !windows

package nat

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"time"
)

// Su Linux e macOS usiamo il comando traceroute di sistema.
func traceroute(ctx context.Context, dest net.IP, maxHop int, timeout time.Duration, avanzamento func(Hop)) ([]Hop, error) {
	sec := int(timeout.Seconds())
	if sec < 1 {
		sec = 1
	}
	cmd := exec.CommandContext(ctx, "traceroute", "-n", "-q", "1",
		"-w", fmt.Sprint(sec), "-m", fmt.Sprint(maxHop), dest.String())
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return nil, fmt.Errorf("traceroute non disponibile: %w", err)
	}
	hops := leggiTraceroute(string(out), dest)
	if avanzamento != nil {
		for _, h := range hops {
			avanzamento(h)
		}
	}
	return hops, nil
}
