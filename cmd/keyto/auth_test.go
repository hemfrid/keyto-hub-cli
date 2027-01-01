package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hemfrid/keyto-hub-cli/internal/auth"
	"github.com/hemfrid/keyto-hub-cli/internal/config"
	"github.com/hemfrid/keyto-hub-cli/internal/hub"
)

// authFixture is a stored, unexpired credential for a fake Hub, with the
// browser login (authRun) stubbed to mint "tok_fresh".
type authFixture struct {
	srv       *httptest.Server
	hubCalls  atomic.Int32
	gotAuth   atomic.Value // the Authorization header of the last Hub call
	authCalls int
}

// newAuthFixture starts a fake Hub whose GET /api/cli/projects answers status,
// stores a credential for it that expires in a day, and stubs authRun.
func newAuthFixture(t *testing.T, status int) *authFixture {
	t.Helper()
	f := &authFixture{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hubCalls.Add(1)
		f.gotAuth.Store(r.Method + " " + r.URL.Path + " " + r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status == http.StatusUnauthorized {
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		_, _ = w.Write([]byte(`{"projects":[]}`))
	}))
	t.Cleanup(f.srv.Close)

	t.Setenv("KEYTO_HOME", t.TempDir())
	t.Setenv("KEYTO_HUB_URL", f.srv.URL)
	f.store(t, time.Now().Add(24*time.Hour))

	orig := authRun
	authRun = func(ctx context.Context, opts auth.Options) (*hub.TokenResponse, error) {
		f.authCalls++
		if opts.HubURL != f.srv.URL {
			t.Errorf("authRun HubURL = %q, want %q", opts.HubURL, f.srv.URL)
		}
		return &hub.TokenResponse{
			Credential: "tok_fresh",
			UserEmail:  "alice@keytogroup.com",
			UserName:   "Alice",
			ExpiresAt:  time.Now().Add(30 * 24 * time.Hour),
		}, nil
	}
	t.Cleanup(func() { authRun = orig })
	return f
}

func (f *authFixture) store(t *testing.T, expires time.Time) {
	t.Helper()
	if err := config.Save(&config.Creds{
		Credential: "tok_stored",
		HubURL:     f.srv.URL,
		UserEmail:  "alice@keytogroup.com",
		UserName:   "Alice",
		ExpiresAt:  expires,
	}); err != nil {
		t.Fatal(err)
	}
}

func storedCredential(t *testing.T) string {
	t.Helper()
	c, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	return c.Credential
}

func runAuthForTest(t *testing.T, args ...string) (stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	if err := runAuthTo(context.Background(), args, &out, &errOut); err != nil {
		t.Fatalf("runAuth error: %v\nstdout: %s\nstderr: %s", err, out.String(), errOut.String())
	}
	return out.String(), errOut.String()
}

// A credential the Hub answers 401 for (revoked, or replaced by a login on
// another machine) goes straight into the login flow, as if --force were given.
func TestRunAuth_HubRefusesStoredCredential_SignsInAgain(t *testing.T) {
	f := newAuthFixture(t, http.StatusUnauthorized)

	out, errOut := runAuthForTest(t)

	if got := f.gotAuth.Load(); got != "GET /api/cli/projects Bearer tok_stored" {
		t.Errorf("Hub call = %v, want GET /api/cli/projects with the stored credential", got)
	}
	if f.authCalls != 1 {
		t.Fatalf("authRun called %d times, want 1 (the login flow)", f.authCalls)
	}
	if strings.Contains(out, "Already authenticated") {
		t.Errorf("must not say Already authenticated for a refused credential; stdout: %q", out)
	}
	if !strings.Contains(errOut, "no longer valid") || !strings.Contains(errOut, "another machine") {
		t.Errorf("stderr should say the credential is no longer valid (revoked or replaced); got: %q", errOut)
	}
	if !strings.Contains(out, "Authenticated as Alice") {
		t.Errorf("stdout should confirm the new sign-in; got: %q", out)
	}
	if got := storedCredential(t); got != "tok_fresh" {
		t.Errorf("stored credential = %q, want tok_fresh", got)
	}
}

// A credential the Hub accepts keeps today's short-circuit: no new token.
func TestRunAuth_HubAcceptsStoredCredential_KeepsShortCircuit(t *testing.T) {
	f := newAuthFixture(t, http.StatusOK)

	out, errOut := runAuthForTest(t)

	if f.hubCalls.Load() != 1 {
		t.Errorf("Hub called %d times, want 1", f.hubCalls.Load())
	}
	if f.authCalls != 0 {
		t.Errorf("authRun called %d times, want 0 (no new token)", f.authCalls)
	}
	if !strings.Contains(out, "Already authenticated as Alice") {
		t.Errorf("stdout should say Already authenticated; got: %q", out)
	}
	if errOut != "" {
		t.Errorf("no warning expected when the Hub accepts the credential; stderr: %q", errOut)
	}
	if got := storedCredential(t); got != "tok_stored" {
		t.Errorf("stored credential = %q, want tok_stored (unchanged)", got)
	}
}

// When the Hub can't say (a 5xx, any status other than 401, or no answer at
// all), the stored credential is kept and the user is told it wasn't checked.
func TestRunAuth_HubCannotCheck_KeepsShortCircuitWithWarning(t *testing.T) {
	for _, status := range []int{http.StatusInternalServerError, http.StatusServiceUnavailable, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			f := newAuthFixture(t, status)

			out, errOut := runAuthForTest(t)

			if f.authCalls != 0 {
				t.Errorf("authRun called %d times, want 0", f.authCalls)
			}
			if !strings.Contains(out, "Already authenticated as Alice") {
				t.Errorf("stdout should keep Already authenticated; got: %q", out)
			}
			if !strings.Contains(errOut, "could not check") || !strings.Contains(errOut, "keyto auth --force") {
				t.Errorf("stderr should warn the credential could not be checked and name --force; got: %q", errOut)
			}
			if got := storedCredential(t); got != "tok_stored" {
				t.Errorf("stored credential = %q, want tok_stored", got)
			}
		})
	}
}

func TestRunAuth_NetworkError_KeepsShortCircuitWithWarning(t *testing.T) {
	f := newAuthFixture(t, http.StatusOK)
	f.srv.Close() // nothing listens at the Hub URL any more

	out, errOut := runAuthForTest(t)

	if f.authCalls != 0 {
		t.Errorf("authRun called %d times, want 0", f.authCalls)
	}
	if !strings.Contains(out, "Already authenticated as Alice") {
		t.Errorf("stdout should keep Already authenticated; got: %q", out)
	}
	if !strings.Contains(errOut, "could not check") {
		t.Errorf("stderr should warn the credential could not be checked; got: %q", errOut)
	}
}

// A Hub that never answers must not stall `keyto auth`: the check is bounded.
func TestRunAuth_HubHangs_CheckIsBounded(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	t.Setenv("KEYTO_HOME", t.TempDir())
	t.Setenv("KEYTO_HUB_URL", srv.URL)
	if err := config.Save(&config.Creds{Credential: "tok_stored", HubURL: srv.URL, UserName: "Alice", UserEmail: "a@x", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	orig := probeTimeout
	probeTimeout = 50 * time.Millisecond
	t.Cleanup(func() { probeTimeout = orig })

	start := time.Now()
	out, errOut := runAuthForTest(t)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("runAuth took %v against a hung Hub; the check must be bounded", d)
	}
	if !strings.Contains(out, "Already authenticated") || !strings.Contains(errOut, "could not check") {
		t.Errorf("want the short-circuit with a warning; stdout %q stderr %q", out, errOut)
	}
}

// --force and an expired credential go straight to login without asking the Hub.
func TestRunAuth_NoHubCheckWhenLoginIsAlreadyDue(t *testing.T) {
	t.Run("force", func(t *testing.T) {
		f := newAuthFixture(t, http.StatusOK)
		runAuthForTest(t, "--force")
		if f.hubCalls.Load() != 0 || f.authCalls != 1 {
			t.Errorf("hub calls %d, authRun calls %d; want 0 and 1", f.hubCalls.Load(), f.authCalls)
		}
	})
	t.Run("expired", func(t *testing.T) {
		f := newAuthFixture(t, http.StatusOK)
		f.store(t, time.Now().Add(-time.Hour))
		runAuthForTest(t)
		if f.hubCalls.Load() != 0 || f.authCalls != 1 {
			t.Errorf("hub calls %d, authRun calls %d; want 0 and 1", f.hubCalls.Load(), f.authCalls)
		}
	})
}
