package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"loginguardlab/src/events"
	"loginguardlab/src/soc"
)

func TestSOCMission(t *testing.T) {
	authFile, err := os.Open("../data/fixtures/eventos-soc.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer authFile.Close()
	auth, err := events.Read(authFile)
	if err != nil {
		t.Fatal(err)
	}
	decoys, err := os.Open("../data/fixtures/iscas.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer decoys.Close()
	timeline, err := soc.Read(decoys, auth)
	if err != nil {
		t.Fatal(err)
	}
	truth, err := os.Open("../data/fixtures/gabarito-soc.json")
	if err != nil {
		t.Fatal(err)
	}
	defer truth.Close()
	report, err := soc.Compare(timeline, auth, truth, soc.DefaultTTL(), soc.NewMemory())
	if err != nil {
		t.Fatal(err)
	}
	if len(timeline) != 25 || len(report.Cards) != 6 {
		t.Fatalf("replay: %d eventos, %d unidades", len(timeline), len(report.Cards))
	}
	m := report.Metrics
	if m.A.TP != 1 || m.A.FP != 1 || m.A.FN != 1 || m.A.LegitimateAffected != 4 || m.B.TP != 2 || m.B.FP != 0 || m.B.FN != 0 || m.B.LegitimateAffected != 1 {
		t.Fatalf("avaliação inesperada: %+v", m)
	}
	branch := report.Cards[0]
	if branch.Origin != "filial" || branch.Level != "baixo" || branch.Action != nil || branch.Alert != nil {
		t.Fatalf("filial: %+v", branch)
	}
	incident := report.Cards[1]
	if incident.Origin != "origem-x" || incident.Score != 100 || incident.Level != "crítico" || incident.AlertSeconds == nil || *incident.AlertSeconds != 6 ||
		incident.ContainmentSeconds == nil || *incident.ContainmentSeconds != 295 || !reflect.DeepEqual(incident.Affected, []string{"i09"}) {
		t.Fatalf("cartão: %+v", incident)
	}
	noEffect, err := soc.Compare(timeline, auth, nil, soc.DefaultTTL(), nil)
	if err != nil || noEffect.Cards[1].Action.Status != "proposta" || noEffect.Cards[1].ContainmentSeconds != nil {
		t.Fatalf("dry-run: %v %+v", err, noEffect.Cards[1])
	}
}

func TestContainmentConcurrentExpiryAndRecurrence(t *testing.T) {
	m := soc.NewMemory()
	start := time.Date(2025, 4, 7, 10, 0, 0, 0, time.UTC)
	base := soc.Action{ID: "single", Scope: "alias", Seconds: 60, Status: "proposta", Accounts: []string{"backup_admin"}}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a := m.Apply(base, start)
			if a.ExpiresAt == nil || !a.ExpiresAt.Equal(start.Add(time.Minute)) {
				t.Errorf("ação duplicada ou TTL incorreto: %+v", a)
			}
		}()
	}
	wg.Wait()
	second := base
	second.ID = "repetida-ativa"
	if a := m.Apply(second, start.Add(time.Second)); a.AppliedAt != nil || !strings.Contains(a.Status, "já ativa") {
		t.Fatalf("segunda ação: %+v", a)
	}
	expired, err := m.Status(base.ID, start.Add(time.Minute))
	if err != nil || !strings.Contains(expired.Status, "expirada") {
		t.Fatalf("expiração: %+v %v", expired, err)
	}
	second.ID = "reincidencia"
	if a := m.Apply(second, start.Add(time.Minute)); a.AppliedAt != nil || !strings.Contains(a.Status, "reincidência") {
		t.Fatalf("reincidência: %+v", a)
	}
	if a := m.Apply(base, start.Add(40*time.Minute)); !strings.Contains(a.Status, "expirada") {
		t.Fatalf("replay prorrogou ação: %+v", a)
	}
	second.ID = "apos-revisao"
	if a := m.Apply(second, start.Add(40*time.Minute)); a.AppliedAt == nil {
		t.Fatalf("novo caso: %+v", a)
	}
}

func TestDemoPrivacyAndRetention(t *testing.T) {
	now := time.Date(2025, 4, 7, 10, 0, 0, 0, time.UTC)
	demo := &soc.Demo{Host: "127.0.0.1:8080", Clock: func() time.Time { return now }, ShowSimulation: true,
		Delay: soc.NewDelay(1, 50*time.Millisecond, 25*time.Millisecond, func(ctx context.Context, _ time.Duration) error { return ctx.Err() })}
	call := func(path, host, remote string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "http://"+host+path, nil)
		r.Host = host
		r.URL.Scheme, r.URL.Host = "", ""
		r.RemoteAddr = remote
		r.Header.Set("Cookie", "inventado-ignorar")
		r.Header.Set("User-Agent", "curl/1.0 marcador-privado")
		r.Header.Set("X-Forwarded-For", "192.0.2.5")
		w := httptest.NewRecorder()
		demo.ServeHTTP(w, r)
		return w
	}
	host, src := "127.0.0.1:8080", "127.0.0.1:12345"
	if got := call("/admin-backup", "outro.local", src).Code; got != http.StatusForbidden {
		t.Fatal(got)
	}
	if got := call("/admin-backup", host, "192.0.2.5:12345").Code; got != http.StatusForbidden {
		t.Fatal(got)
	}
	if got := call("/admin-backup?ignorar=query-marcador", host, src).Code; got != http.StatusNotFound {
		t.Fatal(got)
	}
	body := call("/status", host, src).Body.String()
	for _, blocked := range []string{"query-marcador", "inventado-ignorar", "marcador-privado", "192.0.2.5", "127.0.0.1", "12345"} {
		if strings.Contains(body, blocked) {
			t.Fatalf("campo indevido no status: %s", blocked)
		}
	}
	for _, want := range []string{"/admin-backup", "loopback-v4", "curl", "contagem_retida", "expirada", "atraso_simulado"} {
		if !strings.Contains(body, want) {
			t.Fatalf("ausente %s: %s", want, body)
		}
	}
	for i := 0; i < 133; i++ {
		call("/old-login", host, src)
	}
	var snapshot struct {
		Log []soc.Observation `json:"observacoes"`
	}
	if err := json.Unmarshal(call("/status", host, src).Body.Bytes(), &snapshot); err != nil || len(snapshot.Log) != 128 || snapshot.Log[127].DelayState != "orcamento_esgotado" {
		t.Fatalf("limites: %d %v", len(snapshot.Log), err)
	}
	now = now.Add(15 * time.Minute)
	if err := json.Unmarshal(call("/status", host, src).Body.Bytes(), &snapshot); err != nil || len(snapshot.Log) != 0 {
		t.Fatalf("retenção: %d %v", len(snapshot.Log), err)
	}
}

func TestDelayConcurrencyCancellationAndBudget(t *testing.T) {
	entered := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	delay := soc.NewDelay(1, 25*time.Millisecond, 25*time.Millisecond, func(ctx context.Context, _ time.Duration) error {
		close(entered)
		<-ctx.Done()
		return ctx.Err()
	})
	result := make(chan string, 1)
	go func() { status, _ := delay.Simulate(ctx); result <- status }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("atraso não iniciou")
	}
	if status, _ := delay.Simulate(context.Background()); status != "limite_concorrencia" {
		t.Fatal(status)
	}
	cancel()
	if status := <-result; status != "cancelado" {
		t.Fatal(status)
	}
	if status, _ := delay.Simulate(context.Background()); status != "orcamento_esgotado" {
		t.Fatal(status)
	}
}

func TestSOCDecoysRejectUnknownAliases(t *testing.T) {
	raw := `{"id":"w","timestamp":"2025-04-07T10:00:59Z","origem":"alias","tipo":"rota_isca","servico":"web","conta":"arbitrario","rota":"/old-login"}`
	if _, err := soc.Read(strings.NewReader(raw), nil); err == nil {
		t.Fatal("alias arbitrário aceito")
	}
}
