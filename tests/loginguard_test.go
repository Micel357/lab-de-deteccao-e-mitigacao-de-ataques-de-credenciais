package tests

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"loginguardlab/src/evaluation"
	"loginguardlab/src/events"
	"loginguardlab/src/output"
	"loginguardlab/src/replay"
)

const valid = `{"id":"e1","timestamp":"2025-04-07T10:00:00Z","origem":"o","conta":"c","servico":"s","resultado":"rejeicao"}`

func TestRead(t *testing.T) {
	earlier := strings.ReplaceAll(strings.ReplaceAll(valid, "e1", "e2"), "10:00:00Z", "06:59:59-03:00")
	records, err := events.Read(strings.NewReader(valid + "\n\n" + earlier))
	if err != nil || len(records) != 2 || records[0].ID != "e2" || records[0].Time.Format(time.RFC3339) != "2025-04-07T09:59:59Z" {
		t.Fatalf("ordem ou UTC incorretos: %v, %v", records, err)
	}
	bad := map[string]string{
		"duplicado":              valid + "\n" + valid,
		"truncado":               valid[:len(valid)-1],
		"resultado desconhecido": strings.ReplaceAll(valid, "rejeicao", "outro"),
		"sem fuso":               strings.ReplaceAll(valid, "00Z", "00"),
		"fuso inválido":          strings.ReplaceAll(valid, "00Z", "00+12:60"),
		"chave duplicada":        strings.ReplaceAll(valid, `"id":"e1"`, `"id":"e1","id":"e2"`),
		"chave extra":            strings.ReplaceAll(valid, `"id":"e1"`, `"id":"e1","extra":"x"`),
		"dois objetos":           valid + valid,
		"nulo":                   strings.ReplaceAll(valid, `"e1"`, "null"),
		"linha grande":           strings.Repeat("x", 65537),
		"arquivo vazio":          "\n",
	}
	for name, raw := range bad {
		t.Run(name, func(t *testing.T) {
			if records, err := events.Read(strings.NewReader(raw)); err == nil || records != nil {
				t.Fatalf("esperava erro sem registros: %v, %v", records, err)
			}
		})
	}
}

func TestWindowAndAlertWithoutAction(t *testing.T) {
	start := time.Date(2025, 4, 7, 10, 0, 0, 0, time.UTC)
	input := []events.Event{
		{ID: "before", Time: start.Add(-time.Nanosecond), Origin: "o", Account: "a", Service: "s", Result: events.Rejected},
		{ID: "tech", Time: start, Origin: "o", Account: "a", Service: "s", Result: events.Technical},
	}
	for i, account := range []string{"a", "b", "c", "d"} {
		input = append(input, events.Event{ID: account, Time: start.Add(time.Duration(i+1) * time.Second), Origin: "o", Account: account, Service: "s", Result: events.Rejected})
	}
	units := replay.Run(input)
	if len(units) != 2 || units[0].A.AlertAt != nil || units[0].Rejections != 1 || units[1].Technical != 1 || units[1].Rejections != 4 {
		t.Fatalf("contagem ou limite de janela incorreto: %+v", units)
	}
	u := units[1]
	if u.B.AlertAt == nil || !u.B.AlertAt.Equal(start.Add(4*time.Second)) || u.B.Action != nil || u.A.Action == nil {
		t.Fatalf("alerta e ação incorretos: %+v", u)
	}
}

func TestCLI(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "loginguard")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", binary, "./cmd/loginguard")
	build.Dir = ".."
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, b)
	}
	args := []string{"compare", "-events", "../data/fixtures/eventos.jsonl", "-format", "json"}
	withTruth := append(append([]string{}, args...), "-truth", "../data/fixtures/gabarito.json")
	call := func(args []string) []byte {
		t.Helper()
		b, err := exec.Command(binary, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("CLI: %v %s", err, b)
		}
		return b
	}
	raw := call(withTruth)
	if !bytes.Equal(raw, call(withTruth)) {
		t.Fatal("JSON não determinístico")
	}
	var scored, blind output.Report
	if err := json.Unmarshal(raw, &scored); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(call(args), &blind); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(scored.Units, blind.Units) || blind.Metrics != nil {
		t.Fatal("gabarito alterou decisões")
	}
	if scored.Schema != 1 || scored.Events != 18 || len(scored.Units) != 4 || scored.Metrics == nil {
		t.Fatalf("relatório incompleto: %+v", scored)
	}
	wantA := evaluation.Score{TP: 1, FP: 1, TN: 2, LegitimateAffected: 4}
	wantB := evaluation.Score{TP: 1, TN: 3, LegitimateAffected: 1}
	if scored.Metrics.A != wantA || scored.Metrics.B != wantB {
		t.Fatalf("métricas inesperadas: %+v", scored.Metrics)
	}
	branch, incident := scored.Units[0], scored.Units[1]
	if branch.A.AlertAt == nil || branch.B.AlertAt != nil || incident.B.AlertAt == nil || incident.B.Action == nil ||
		!reflect.DeepEqual(incident.B.Action.EventIDs, []string{"i05", "i07"}) {
		t.Fatalf("decisões inesperadas: filial %+v, incidente %+v", branch, incident)
	}
	bad := filepath.Join(t.TempDir(), "malformado.jsonl")
	if err := os.WriteFile(bad, []byte(valid+"\n{"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "compare", "-events", bad)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err == nil || len(stdout) != 0 || !strings.Contains(stderr.String(), "linha 2") {
		t.Fatalf("erro esperado na linha 2 sem relatório: %v %q %q", err, stdout, stderr.String())
	}
}
