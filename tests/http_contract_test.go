package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"loginguardlab/src/soc"
)

func contractDemo(host string, now time.Time) *soc.Demo {
	return &soc.Demo{
		Host: host, Clock: func() time.Time { return now },
		Delay: soc.NewDelay(1, time.Second, 25*time.Millisecond, func(ctx context.Context, _ time.Duration) error {
			return ctx.Err()
		}),
	}
}

func checkHeaders(t *testing.T, headers http.Header, allow string) {
	t.Helper()
	for name, want := range map[string]string{
		"Content-Type":           "application/json; charset=utf-8",
		"Cache-Control":          "no-store",
		"X-Content-Type-Options": "nosniff",
		"Allow":                  allow,
	} {
		if got := headers.Get(name); got != want {
			t.Errorf("%s = %q, esperado %q", name, got, want)
		}
	}
}

func TestDemoHTTPContract(t *testing.T) {
	const host = "127.0.0.1:8080"
	const loopback = "127.0.0.1:12345"
	now := time.Date(2025, 4, 7, 7, 4, 59, 0, time.FixedZone("fixture", -3*3600))
	cases := []struct {
		name, method, path, host, peer, body string
		status                               int
		signal                               bool
	}{
		{"admin", "GET", "/admin-backup", host, loopback, "", 404, true},
		{"old-login", "GET", "/old-login", host, loopback, "", 404, true},
		{"portal", "GET", "/portal-interno", host, loopback, "", 404, true},
		{"inexistente", "GET", "/normal", host, loopback, "", 404, false},
		{"status", "GET", "/status", host, loopback, "", 200, false},
		{"metodo", "POST", "/old-login", host, loopback, "", 405, false},
		{"corpo", "GET", "/old-login", host, loopback, "corpo-sintetico", 400, false},
		{"host-divergente", "GET", "/old-login", "outro.local", loopback, "", 403, false},
		{"origem-documental", "GET", "/old-login", host, "192.0.2.5:12345", "", 403, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			demo := contractDemo(host, now)
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			r.Host, r.RemoteAddr = tc.host, tc.peer
			w := httptest.NewRecorder()
			demo.ServeHTTP(w, r)
			if got := w.Code; got != tc.status {
				t.Fatalf("status = %d; esperado %d", got, tc.status)
			}
			allow := ""
			if tc.status == http.StatusMethodNotAllowed {
				allow = "GET, HEAD"
			}
			checkHeaders(t, w.Header(), allow)
			if tc.signal {
				var message struct {
					Text string `json:"mensagem"`
				}
				decodeExact(t, w.Body.Bytes(), &message)
				if message.Text != "Isca local inerte; sinal enviado à triagem local." {
					t.Fatalf("mensagem inesperada: %q", message.Text)
				}
			} else if tc.path != "/status" && w.Body.Len() != 0 {
				t.Fatal("resposta normal ou recusada retornou corpo inesperado")
			}
			status := httptest.NewRequest(http.MethodGet, "/status", nil)
			status.Host, status.RemoteAddr = host, loopback
			snapshot := httptest.NewRecorder()
			demo.ServeHTTP(snapshot, status)
			var got demoStatus
			decodeExact(t, snapshot.Body.Bytes(), &got)
			if !tc.signal {
				if got.Log == nil || got.Counts == nil || len(got.Log) != 0 || len(got.Counts) != 0 {
					t.Fatalf("endpoint normal ou requisição recusada gerou sinal: %+v", got)
				}
				return
			}
			if len(got.Log) != 1 || len(got.Counts) != 1 {
				t.Fatalf("esperado um sinal e uma contagem: %+v", got)
			}
			if entry := got.Log[0]; entry.Route != tc.path || entry.Kind != soc.Web ||
				entry.Source != "loopback-v4" || entry.Time.Format(time.RFC3339) != "2025-04-07T10:04:59Z" {
				t.Fatalf("sinal inesperado: %+v", entry)
			}
			if count := got.Counts[0]; count.Route != tc.path || count.Count != 1 ||
				count.Start.Format(time.RFC3339) != "2025-04-07T10:00:00Z" {
				t.Fatalf("janela inesperada: %+v", count)
			}
		})
	}
}

type demoStatus struct {
	Log    []soc.Observation `json:"observacoes"`
	Counts []soc.Count       `json:"contagens"`
}

func decodeExact(t *testing.T, raw []byte, destination any) {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(destination); err != nil {
		t.Fatalf("contrato JSON: %v", err)
	}
	if d.Decode(new(json.RawMessage)) != io.EOF {
		t.Fatal("há dados depois da resposta JSON")
	}
}

func TestDemoLoopback(t *testing.T) {
	now := time.Date(2025, 4, 7, 10, 5, 0, 0, time.UTC)
	server := httptest.NewUnstartedServer(nil)
	host := server.Listener.Addr().String()
	if !strings.HasPrefix(host, "127.0.0.1:") {
		server.Listener.Close()
		t.Fatalf("integração exige loopback IPv4, obtido %q", host)
	}
	server.Config.Handler = contractDemo(host, now)
	server.Config.ReadHeaderTimeout = 2 * time.Second
	server.Config.WriteTimeout = 2 * time.Second
	server.Start()
	defer server.Close()
	client := server.Client()
	client.Timeout = 2 * time.Second

	call := func(method, path string, want int) []byte {
		t.Helper()
		r, err := http.NewRequest(method, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.AddCookie(&http.Cookie{Name: "fixture", Value: "marcador-cookie"})
		r.Header.Set("User-Agent", "curl/1.0 marcador-agente")
		r.Header.Set("Authorization", "marcador-autorizacao")
		r.Header.Set("X-Fixture", "marcador-cabecalho")
		r.Header.Set("X-Forwarded-For", "192.0.2.8")
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != want {
			t.Fatalf("%s %s: status %d, esperado %d", method, path, response.StatusCode, want)
		}
		checkHeaders(t, response.Header, "")
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		if method == http.MethodHead && len(body) != 0 {
			t.Fatalf("HEAD %s retornou corpo", path)
		}
		return body
	}
	for _, route := range []string{"/admin-backup", "/old-login", "/portal-interno"} {
		call(http.MethodHead, route, http.StatusNotFound)
		call(http.MethodGet, route+"?fixture=marcador-query", http.StatusNotFound)
	}
	call(http.MethodHead, "/normal", http.StatusNotFound)
	call(http.MethodHead, "/status", http.StatusOK)
	raw := call(http.MethodGet, "/status", http.StatusOK)
	for _, marker := range []string{"marcador-", "192.0.2.8", host} {
		if bytes.Contains(raw, []byte(marker)) {
			t.Errorf("status reteve marcador fictício %q", marker)
		}
	}
	var snapshot demoStatus
	decodeExact(t, raw, &snapshot)
	if len(snapshot.Log) != 6 || len(snapshot.Counts) != 3 {
		t.Fatalf("cada GET/HEAD de isca deve registrar um sinal: %+v", snapshot)
	}
	for _, entry := range snapshot.Log {
		if entry.Agent != "curl" || entry.Source != "loopback-v4" || !entry.Time.Equal(now) {
			t.Errorf("projeção do evento inesperada: %+v", entry)
		}
	}
	for _, count := range snapshot.Counts {
		if count.Count != 2 || !count.Start.Equal(now) {
			t.Errorf("contagem inesperada: %+v", count)
		}
	}
}
