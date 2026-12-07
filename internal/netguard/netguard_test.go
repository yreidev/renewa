package netguard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSSRFBlocksPrivateLoopbackAndMetadataTargets(t *testing.T) {
	guard := New(func() bool { return false })
	ctx := context.Background()

	blockedTargets := []string{
		"http://127.0.0.1:3000/api/health",
		"http://localhost:8080/admin",
		"http://[::1]:80/",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.8:9000",
		"http://172.16.12.4:443",
		"http://192.168.1.1",
		"http://100.64.0.10",
		"http://[fd00::1234]:8080",
		"file:///etc/passwd",
	}

	for _, target := range blockedTargets {
		err := guard.ValidateTarget(ctx, target)
		if err == nil || !errors.Is(err, ErrBlocked) {
			t.Fatalf("expected SSRF block for %q, got err=%v", target, err)
		}
	}

	// Socket-level dialer must also block direct loopback HTTP connections
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := guard.HTTPClient(2 * time.Second)
	if _, err := client.Get(srv.URL); err == nil {
		t.Fatalf("expected socket-level SSRF block when dialing local httptest server %s", srv.URL)
	}

	// When private LAN monitoring is explicitly enabled by administrator, local probe is permitted
	lanGuard := New(func() bool { return true })
	resp, err := lanGuard.HTTPClient(2 * time.Second).Get(srv.URL)
	if err != nil {
		t.Fatalf("expected LAN-enabled guard to permit local server, got err=%v", err)
	}
	_ = resp.Body.Close()
}
