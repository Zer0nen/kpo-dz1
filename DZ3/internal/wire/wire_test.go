package wire

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"sync/atomic"
	"testing"
	"time"
)

func TestTimeoutAfterResponseHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":`)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()

	var received atomic.Bool
	ctx := httptrace.WithClientTrace(context.Background(), &httptrace.ClientTrace{
		GotFirstResponseByte: func() { received.Store(true) },
	})
	client := server.Client()
	client.Timeout = 300 * time.Millisecond
	var report Report
	err := Call(ctx, client, http.MethodGet, server.URL, "", nil, &report)
	if !received.Load() {
		t.Fatal("тестовый сервер не успел отправить заголовки")
	}
	if !isTimeout(err) || UpstreamError("Analyze", err).Status != http.StatusGatewayTimeout {
		t.Fatalf("тайм-аут чтения JSON должен давать 504, получено %v", err)
	}
}

func TestMalformedJSONResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status": !}`)
	}))
	defer server.Close()

	var report Report
	err := Call(context.Background(), server.Client(), http.MethodGet, server.URL, "", nil, &report)
	if err == nil || UpstreamError("Analyze", err).Status != http.StatusBadGateway {
		t.Fatalf("некорректный JSON должен давать 502, получено %v", err)
	}
}
