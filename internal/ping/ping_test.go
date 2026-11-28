package ping

import (
	"net"
	"testing"
	"time"
)

func TestTCPLocalhost(t *testing.T) {
	r := TCP(net.IPv4(127, 0, 0, 1), time.Second)
	if !r.Raggiunto {
		t.Fatalf("localhost dovrebbe rispondere: %+v", r)
	}
}
