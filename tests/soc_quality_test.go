package tests

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"loginguardlab/src/events"
	"loginguardlab/src/soc"
)

func authRecords(t *testing.T, input string) []events.Event {
	t.Helper()
	records, err := events.Read(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func missionReport(t *testing.T, auth []events.Event, decoys string, executor soc.Executor) soc.Report {
	t.Helper()
	timeline, err := soc.Read(strings.NewReader(decoys), auth)
	if err != nil {
		t.Fatal(err)
	}
	report, err := soc.Compare(timeline, auth, nil, soc.DefaultTTL(), executor)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

const webEvidence = `{"id":"web-a","timestamp":"2025-04-07T07:04:59-03:00","origem":"origem-x","tipo":"rota_isca","servico":"web","rota":"/old-login","conta":"backup_admin"}`
const smbEvidence = `{"id":"smb-a","timestamp":"2025-04-07T10:05:00Z","origem":"origem-x","tipo":"arquivo_isca","servico":"smb","id_isca":"isca-arquivo-01","conta":"backup_admin"}`

func TestSOCEvidenceContract(t *testing.T) {
	auth := authRecords(t, valid)
	cases := []struct{ name, raw string }{
		{"erro-json", "{"},
		{"campo-extra", strings.Replace(webEvidence, `"id":"web-a"`, `"id":"web-a","extra":"fixture"`, 1)},
		{"servico-inconsistente", strings.Replace(webEvidence, `"servico":"web"`, `"servico":"smb"`, 1)},
		{"arquivo-desconhecido", strings.Replace(smbEvidence, "isca-arquivo-01", "isca-desconhecida", 1)},
		{"data-sem-fuso", strings.Replace(webEvidence, "-03:00", "", 1)},
		{"id-entre-fontes", strings.Replace(webEvidence, "web-a", "e1", 1)},
		{"id-repetido", webEvidence + "\n" + webEvidence},
		{"documento-excedente", webEvidence + " {}"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := soc.Read(strings.NewReader(tc.raw), auth)
			if err == nil || result != nil {
				t.Fatalf("esperada rejeição atômica, resultado=%v, erro=%v", result, err)
			}
		})
	}
}

func TestSOCReplayOrder(t *testing.T) {
	report := missionReport(t, nil, smbEvidence+"\n"+webEvidence, nil)
	if len(report.Cards) != 2 || len(report.Timeline) != 2 {
		t.Fatalf("fronteira deve dividir duas janelas: %+v", report)
	}
	if got := report.Timeline[0].Time.Format(time.RFC3339); got != "2025-04-07T10:04:59Z" {
		t.Fatalf("UTC = %s", got)
	}
	if report.Cards[0].End.Format(time.RFC3339) != "2025-04-07T10:05:00Z" ||
		!report.Cards[0].End.Equal(report.Cards[1].Start) || report.Cards[0].Score != 40 || report.Cards[1].Score != 20 {
		t.Fatal("correlação atravessou fronteira de janela ou escore mudou")
	}
	third := strings.NewReplacer("web-a", "aaa", "07:04:59-03:00", "10:04:59Z", "/old-login", "/portal-interno").Replace(webEvidence)
	authA := strings.Replace(valid, `"servico":"s"`, `"servico":"portal"`, 1)
	authB := strings.NewReplacer("e1", "e2", "10:00:00Z", "07:00:00-03:00").Replace(authA)
	first := missionReport(t, authRecords(t, authA+"\n"+authB), webEvidence+"\n"+third+"\n"+smbEvidence, soc.NewMemory())
	second := missionReport(t, authRecords(t, authB+"\n"+authA), smbEvidence+"\n"+third+"\n"+webEvidence, soc.NewMemory())
	ids := []string{"e1", "e2", "aaa", "web-a", "smb-a"}
	for i, id := range ids {
		if first.Timeline[i].ID != id {
			t.Fatalf("desempate por ID: %+v", first.Timeline)
		}
	}
	a, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatal("reordenar os JSON Lines mudou o relatório serializado")
	}
}

func TestAdaptiveSignals(t *testing.T) {
	rejections := func(names ...string) []events.Event {
		var lines []string
		for i, name := range names {
			lines = append(lines, fmt.Sprintf(`{"id":"e%d","timestamp":"2025-04-07T10:04:%02dZ","origem":"origem-x","conta":%q,"servico":"portal","resultado":"rejeicao"}`, i, i, name))
		}
		if len(lines) == 0 {
			return nil
		}
		return authRecords(t, strings.Join(lines, "\n"))
	}
	routeOnly := strings.Replace(webEvidence, `,"conta":"backup_admin"`, "", 1)
	smbSameWindow := strings.Replace(smbEvidence, "10:05:00Z", "10:04:58Z", 1)
	for _, tc := range []struct {
		name             string
		auth             []events.Event
		decoys           string
		score            int
		level            string
		alert, reference bool
	}{
		{"mesma-conta", rejections("a", "a", "a", "a"), "", 10, "baixo", false, true},
		{"tres-contas", rejections("a", "b", "c", "a"), "", 25, "médio", false, true},
		{"rota", nil, routeOnly, 20, "médio", true, false},
		{"conta-isca", rejections("backup_admin"), "", 20, "médio", false, false},
		{"correlacao", nil, webEvidence + "\n" + smbSameWindow, 65, "alto", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := missionReport(t, tc.auth, tc.decoys, nil)
			card := result.Cards[0]
			if card.Score != tc.score || card.Level != tc.level || (card.Alert != nil) != tc.alert ||
				(result.Reference[0].Decision.AlertAt != nil) != tc.reference {
				t.Fatalf("expectativa dos sinais divergente: %+v", card)
			}
			if tc.name == "correlacao" {
				found := slices.ContainsFunc(card.Signals, func(s soc.Signal) bool {
					return s.Weight == 25 && slices.Equal(s.Evidence, []string{"smb-a", "web-a"})
				})
				if !found {
					t.Fatalf("evidências web/SMB ausentes: %+v", card.Signals)
				}
			}
		})
	}
}

func TestSOCSimulationScope(t *testing.T) {
	record := func(id, ts, origin, account, result string) string {
		return fmt.Sprintf(`{"id":%q,"timestamp":%q,"origem":%q,"conta":%q,"servico":"portal","resultado":%q}`, id, "2025-04-07T"+ts+"Z", origin, account, result)
	}
	auth := authRecords(t, strings.Join([]string{
		record("antes", "10:04:59.999", "origem-x", "backup_admin", "sucesso"),
		record("no-inicio", "10:05:00", "origem-x", "backup_admin", "sucesso"),
		record("outra-conta", "10:05:01", "origem-x", "conta-legitima", "sucesso"),
		record("outra-origem", "10:05:02", "origem-y", "backup_admin", "sucesso"),
		record("tecnico", "10:05:03", "origem-x", "backup_admin", "erro_tecnico"),
		record("dentro", "10:09:59.999", "origem-x", "backup_admin", "rejeicao"),
		record("na-expiracao", "10:10:00", "origem-x", "backup_admin", "sucesso"),
	}, "\n"))
	card := missionReport(t, auth, webEvidence, soc.NewMemory()).Cards[0]
	if card.Action == nil || card.Action.Status != "contenção simulada ativa" || card.Action.AppliedAt == nil || card.Action.ExpiresAt == nil ||
		card.Action.ExpiresAt.Sub(*card.Action.AppliedAt) != 5*time.Minute || card.Action.Scope != "origem-x" ||
		!slices.Equal(card.Action.Accounts, []string{"backup_admin"}) ||
		!slices.Equal(card.Affected, []string{"no-inicio", "dentro"}) {
		t.Fatalf("escopo/TTL divergente: %+v; ação %+v", card, card.Action)
	}
}

func readFixture(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile("../data/" + path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPublishedFixturePrivacy(t *testing.T) {
	allowedAccounts := []string{"f-a", "f-b", "f-c", "i-a", "i-b", "i-c", "i-d", "r-a"}
	id := regexp.MustCompile(`^[firsw][0-9]{2}$`)
	check := func(e soc.Event) {
		t.Helper()
		if !id.MatchString(e.ID) || !slices.Contains([]string{"filial", "origem-x", "origem-y", "ruido"}, e.Source) ||
			(!slices.Contains(allowedAccounts, e.Account) && !soc.IsAccount(e.Account)) {
			t.Errorf("registro %q escapou da lista de pseudônimos dos fixtures", e.ID)
		}
	}
	for _, path := range []string{"fixtures/eventos.jsonl", "fixtures/eventos-soc.jsonl"} {
		t.Run(path, func(t *testing.T) {
			auth := authRecords(t, readFixture(t, path))
			full, err := soc.Read(strings.NewReader(readFixture(t, "fixtures/iscas.jsonl")), auth)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range full {
				check(e)
			}
		})
	}
	for path, want := range map[string]string{
		"iscas/credenciais_teste.txt":    "ID_DA_ISCA=isca-arquivo-01\nAMOSTRA FICTÍCIA SEM CREDENCIAIS\n",
		"iscas/backup_configuracao.conf": "# Cenário fictício, sem valores operacionais\nid_da_isca=isca-arquivo-02\nperfil=simulacao\n",
		"iscas/usuarios_2026.csv":        "id_da_isca,alias_sintetico\nisca-arquivo-03,svc_monitoramento\n",
	} {
		if got := readFixture(t, path); got != want {
			t.Errorf("%s diverge do conteúdo sintético aprovado", path)
		}
	}
}
