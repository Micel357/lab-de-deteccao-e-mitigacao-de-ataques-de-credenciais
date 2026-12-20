package soc

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"

	"loginguardlab/src/events"
)

const (
	Window = 5 * time.Minute
	Web    = "rota_isca"
	SMB    = "arquivo_isca"
	Auth   = "autenticacao"
)

type Decoy struct {
	Name string `json:"nome"`
	ID   string `json:"id_isca"`
}

var Files = [...]Decoy{{"credenciais_teste.txt", "isca-arquivo-01"}, {"backup_configuracao.conf", "isca-arquivo-02"}, {"usuarios_2026.csv", "isca-arquivo-03"}}

func IsAccount(s string) bool {
	switch s {
	case "backup_admin", "financeiro_old", "svc_monitoramento":
		return true
	}
	return false
}
func IsRoute(s string) bool {
	switch s {
	case "/admin-backup", "/old-login", "/portal-interno":
		return true
	}
	return false
}

type Event struct {
	ID      string    `json:"id"`
	Time    time.Time `json:"timestamp"`
	Source  string    `json:"origem"`
	Kind    string    `json:"tipo"`
	Service string    `json:"servico"`
	Account string    `json:"conta,omitempty"`
	Result  string    `json:"resultado,omitempty"`
	Route   string    `json:"rota,omitempty"`
	File    string    `json:"id_isca,omitempty"`
	Agent   string    `json:"-"`
}

var alias = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// Read merges static web/SMB evidence with the V1 auth stream.
func Read(r io.Reader, auth []events.Event) ([]Event, error) {
	if len(auth) > 10000 {
		return nil, fmt.Errorf("SOC: limite de 10000 eventos de autenticação")
	}
	result := make([]Event, 0, len(auth))
	seen := map[string]bool{}
	for _, a := range auth {
		seen[a.ID] = true
		result = append(result, Event{ID: a.ID, Time: a.Time, Source: a.Origin, Kind: Auth, Service: a.Service, Account: a.Account, Result: a.Result})
	}
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 1024), 4096)
	for line := 1; s.Scan(); line++ {
		if strings.TrimSpace(s.Text()) == "" {
			continue
		}
		if len(result) >= 10000 {
			return nil, fmt.Errorf("SOC: limite de 10000 eventos")
		}
		d := json.NewDecoder(strings.NewReader(s.Text()))
		d.DisallowUnknownFields()
		var e Event
		if err := d.Decode(&e); err != nil {
			return nil, fmt.Errorf("iscas linha %d: JSON inválido", line)
		}
		if d.Decode(new(json.RawMessage)) != io.EOF || !validDecoy(e) || seen[e.ID] {
			return nil, fmt.Errorf("iscas linha %d: evento inválido ou ID repetido", line)
		}
		seen[e.ID] = true
		e.Time = e.Time.UTC()
		result = append(result, e)
	}
	if err := s.Err(); err != nil {
		return nil, fmt.Errorf("ler iscas: %w", err)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Time.Equal(result[j].Time) {
			return result[i].ID < result[j].ID
		}
		return result[i].Time.Before(result[j].Time)
	})
	return result, nil
}
func validDecoy(e Event) bool {
	if !alias.MatchString(e.ID) || !alias.MatchString(e.Source) || e.Time.IsZero() || e.Time.UTC().Year() < 1 || e.Time.UTC().Year() > 9999 || e.Result != "" || (e.Account != "" && !IsAccount(e.Account)) {
		return false
	}
	switch e.Kind {
	case Web:
		return e.Service == "web" && IsRoute(e.Route) && e.File == ""
	case SMB:
		if e.Service != "smb" || e.Route != "" {
			return false
		}
		for _, f := range Files {
			if f.ID == e.File {
				return true
			}
		}
	}
	return false
}
