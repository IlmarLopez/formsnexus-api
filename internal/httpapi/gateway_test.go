package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

// newEvent decodes an event as API Gateway writes it, with the names of the
// headers in lower case.
func newEvent(t *testing.T, body string, isBase64 bool) events.APIGatewayV2HTTPRequest {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"version":        "2.0",
		"routeKey":       "$default",
		"rawPath":        path,
		"rawQueryString": "",
		"headers": map[string]string{
			"accept":       "*/*",
			"content-type": formType,
			"origin":       origin,
		},
		"requestContext": map[string]any{
			"domainName": "api.example.com",
			"http":       map[string]string{"method": "POST", "path": path, "sourceIp": "192.0.2.1"},
		},
		"body":            body,
		"isBase64Encoded": isBase64,
	})
	if err != nil {
		t.Fatal(err)
	}
	var event events.APIGatewayV2HTTPRequest
	if err := json.Unmarshal(data, &event); err != nil {
		t.Fatal(err)
	}
	return event
}

func TestGateway(t *testing.T) {
	const body = "text=%C2%A1Hola%21"
	tests := []struct {
		name  string
		event events.APIGatewayV2HTTPRequest
	}{
		{"plain body", newEvent(t, body, false)},
		{"base64 body", newEvent(t, base64.StdEncoding.EncodeToString([]byte(body)), true)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newStore()
			h, _ := newTestHandler(store)
			w, err := Gateway(h)(t.Context(), tt.event)
			if err != nil {
				t.Fatalf("Gateway: %v", err)
			}
			if w.StatusCode != http.StatusCreated {
				t.Fatalf("status = %d, want 201; body: %s", w.StatusCode, w.Body)
			}
			calls := store.SaveSubmissionCalls()
			if len(calls) != 1 {
				t.Fatalf("SaveSubmission was called %d times, want 1", len(calls))
			}
			if got := calls[0].S.Fields[0].Values[0]; got != "¡Hola!" {
				t.Errorf("text = %q, want ¡Hola!", got)
			}
			if got, want := w.Headers["Location"], path+"/"+calls[0].S.ID; got != want {
				t.Errorf("Location = %q, want %q", got, want)
			}
		})
	}
}

func TestGatewayMalformedEvent(t *testing.T) {
	h, _ := newTestHandler(newStore())
	if _, err := Gateway(h)(t.Context(), newEvent(t, "%", true)); err == nil {
		t.Error("Gateway accepted a body that is not base64")
	}
}

func TestGatewayRequest(t *testing.T) {
	event := newEvent(t, "", false)
	event.RawPath = "/a b/%"
	event.RawQueryString = "x=1&x=2"
	var got *http.Request
	h := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r })
	w, err := Gateway(h)(context.Background(), event)
	if err != nil {
		t.Fatalf("Gateway: %v", err)
	}
	if got.URL.Path != event.RawPath || got.URL.RawQuery != event.RawQueryString {
		t.Errorf("URL = %v, want path %q and query %q", got.URL, event.RawPath, event.RawQueryString)
	}
	if got.Host != "api.example.com" || got.RemoteAddr != "192.0.2.1" {
		t.Errorf("Host = %q and RemoteAddr = %q", got.Host, got.RemoteAddr)
	}
	if w.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200 when the handler writes nothing", w.StatusCode)
	}
}
