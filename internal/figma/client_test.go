package figma

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeFigma struct {
	nodeCalls  atomic.Int32
	nodesBody  string
	statusSeq  []int // status codes for successive nodes calls (default 200)
	retryAfter string
}

func (f *fakeFigma) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Figma-Token") != "test-token" {
			t.Errorf("missing token header")
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/nodes"):
			n := int(f.nodeCalls.Add(1)) - 1
			if n < len(f.statusSeq) && f.statusSeq[n] != http.StatusOK {
				w.Header().Set("Retry-After", f.retryAfter)
				w.WriteHeader(f.statusSeq[n])
				return
			}
			_, _ = w.Write([]byte(f.nodesBody))
		case strings.HasPrefix(r.URL.Path, "/v1/files/"):
			_, _ = w.Write([]byte(`{"version":"100"}`))
		default:
			http.NotFound(w, r)
		}
	})
}

func newTestClient(t *testing.T, srv *httptest.Server) (*Client, *[]time.Duration) {
	slept := &[]time.Duration{}
	return &Client{
		BaseURL:  srv.URL,
		Token:    "test-token",
		HTTP:     srv.Client(),
		CacheDir: t.TempDir(),
		Sleep:    func(d time.Duration) { *slept = append(*slept, d) },
	}, slept
}

func fixtureBody(t *testing.T) string {
	data, err := os.ReadFile("../../testdata/figma/card.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestFetchCachesByVersion(t *testing.T) {
	f := &fakeFigma{nodesBody: fixtureBody(t)}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	c, _ := newTestClient(t, srv)

	first, err := c.Fetch(context.Background(), "FIXTUREKEY000", []string{"1:1"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Cache != "miss" || first.Response.Nodes["1:1"] == nil {
		t.Fatalf("first fetch = %+v", first)
	}
	second, err := c.Fetch(context.Background(), "FIXTUREKEY000", []string{"1:1"})
	if err != nil {
		t.Fatal(err)
	}
	if second.Cache != "hit" || f.nodeCalls.Load() != 1 {
		t.Fatalf("second fetch cache=%s nodeCalls=%d", second.Cache, f.nodeCalls.Load())
	}
	c.Refresh = true
	if third, _ := c.Fetch(context.Background(), "FIXTUREKEY000", []string{"1:1"}); third.Cache != "miss" || f.nodeCalls.Load() != 2 {
		t.Fatalf("refresh did not refetch")
	}
}

func TestFetchNullNodeIsAnError(t *testing.T) {
	f := &fakeFigma{nodesBody: `{"version":"100","nodes":{"9:9":null}}`}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	c, _ := newTestClient(t, srv)
	_, err := c.Fetch(context.Background(), "FIXTUREKEY000", []string{"9:9"})
	if err == nil || !strings.Contains(err.Error(), "9:9") {
		t.Fatalf("err = %v, want node 9:9 not found", err)
	}
}

func TestRateLimitRetriedOnce(t *testing.T) {
	f := &fakeFigma{nodesBody: fixtureBody(t), statusSeq: []int{429}, retryAfter: "7"}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	c, slept := newTestClient(t, srv)
	if _, err := c.Fetch(context.Background(), "FIXTUREKEY000", []string{"1:1"}); err != nil {
		t.Fatal(err)
	}
	if len(*slept) != 1 || (*slept)[0] != 7*time.Second {
		t.Fatalf("slept = %v, want one 7s wait", *slept)
	}
}

func TestRateLimitTwiceFails(t *testing.T) {
	f := &fakeFigma{nodesBody: fixtureBody(t), statusSeq: []int{429, 429}, retryAfter: "3"}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	c, _ := newTestClient(t, srv)
	_, err := c.Fetch(context.Background(), "FIXTUREKEY000", []string{"1:1"})
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("err = %v, want rate limit error", err)
	}
}

func TestHTTPErrorIsReported(t *testing.T) {
	f := &fakeFigma{nodesBody: fixtureBody(t), statusSeq: []int{403}}
	srv := httptest.NewServer(f.handler(t))
	defer srv.Close()
	c, _ := newTestClient(t, srv)
	_, err := c.Fetch(context.Background(), "FIXTUREKEY000", []string{"1:1"})
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v, want HTTP 403", err)
	}
}

func TestChunkIDsKeepsURLsShort(t *testing.T) {
	var ids []string
	for i := 0; i < 400; i++ {
		ids = append(ids, "123:4567")
	}
	chunks := chunkIDs("https://api.figma.com", "FIXTUREKEY000", ids)
	total := 0
	for _, ch := range chunks {
		total += len(ch)
		u := len("https://api.figma.com/v1/files/FIXTUREKEY000/nodes?ids=") + len(strings.Join(ch, "%2C"))
		if u > maxURLLen {
			t.Fatalf("chunk URL length %d > %d", u, maxURLLen)
		}
	}
	if total != len(ids) || len(chunks) < 2 {
		t.Fatalf("chunks=%d total=%d", len(chunks), total)
	}
}

func TestNewClientNeedsToken(t *testing.T) {
	t.Setenv("FIGMA_TOKEN", "")
	if _, err := NewClient(); err == nil || !strings.Contains(err.Error(), "FIGMA_TOKEN") {
		t.Fatalf("err = %v", err)
	}
}
