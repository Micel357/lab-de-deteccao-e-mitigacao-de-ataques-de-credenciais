package soc

import (
	"fmt"
	"sort"
	"time"

	"loginguardlab/src/events"
	"loginguardlab/src/replay"
)

type Signal struct {
	Name     string   `json:"sinal"`
	Weight   int      `json:"peso"`
	Evidence []string `json:"evidencias"`
}
type Card struct {
	ID string `json:"id"`
	replay.Key
	First              time.Time  `json:"primeiro_evento_utc"`
	End                time.Time  `json:"fim_utc"`
	Level              string     `json:"severidade"`
	WebCount           int        `json:"eventos_web"`
	SMBCount           int        `json:"eventos_smb"`
	Score              int        `json:"escore"`
	Decision           string     `json:"decisao"`
	AlertReason        string     `json:"motivo_primeiro_alerta,omitempty"`
	Reason             string     `json:"motivo"`
	Routes             []string   `json:"rotas"`
	Services           []string   `json:"servicos"`
	Signals            []Signal   `json:"sinais"`
	Alert              *time.Time `json:"primeiro_alerta_utc"`
	AlertSeconds       *float64   `json:"deteccao_segundos"`
	ContainmentSeconds *float64   `json:"contencao_simulada_segundos"`
	Action             *Action    `json:"acao,omitempty"`
	Affected           []string   `json:"eventos_abrangidos"`
}
type linkKey struct {
	start   time.Time
	account string
}
type evidence struct {
	web, smb bool
	sources  map[string]bool
	ids      []string
}
type unitState struct {
	smbID                      string
	alertReason                string
	key                        replay.Key
	first                      time.Time
	rejections                 []string
	accounts, routes, services map[string]string
	baitAccount                string
	baitAccounts               map[string]bool
	route                      string
	correlation, distributed   []string
	webCount, smbCount         int
	alert                      *time.Time
}

type policy interface{ Decide(*unitState, TTL) Card }
type Adaptive struct{}

func (Adaptive) Decide(u *unitState, t TTL) Card {
	c := Card{Key: u.key, First: u.first, WebCount: u.webCount, SMBCount: u.smbCount, End: u.key.Start.Add(Window), Routes: sortedKeys(u.routes), Services: sortedKeys(u.services), Signals: []Signal{}, Affected: []string{}}
	c.ID = fmt.Sprintf("soc-%s-%s-%s", u.key.Start.Format("20060102T150405Z"), u.key.Origin, u.key.Service)
	add := func(name string, weight int, ids []string) {
		c.Score += weight
		c.Signals = append(c.Signals, Signal{name, weight, ids})
	}
	if len(u.rejections) >= 4 {
		add("volume de rejeições", 10, u.rejections[:4])
	}
	if u.baitAccount != "" {
		add("conta-isca", 20, []string{u.baitAccount})
	}
	if u.route != "" {
		add("rota-isca", 20, []string{u.route})
	}
	if len(u.accounts) >= 3 {
		add("multiplicidade de contas rejeitadas", 15, firstIDs(u.accounts, 3))
	}
	if len(u.routes) >= 2 {
		add("diversidade de rotas-isca", 10, firstIDs(u.routes, 2))
	}
	if u.smbID != "" {
		add("arquivo-isca observado", 0, []string{u.smbID})
	}
	if len(u.correlation) != 0 {
		add("correlação web + SMB", 25, u.correlation)
	}
	if len(u.distributed) != 0 {
		add("atividade distribuída com a mesma conta-isca", 0, u.distributed)
	}
	level := 0
	switch {
	case c.Score >= 75:
		level = 3
	case c.Score >= 40:
		level = 2
	case c.Score >= 20:
		level = 1
	}
	if len(u.distributed) != 0 && level >= 1 && level < 3 {
		level++
	}
	c.Level = []string{"baixo", "médio", "alto", "crítico"}[level]
	c.Decision = []string{"registrar", "recomendar limitação", "alertar e propor revisão de contenção temporária", "abrir incidente e recomendar contenção com revisão humana"}[level]
	c.Reason = "limiares de escore 20/40/75; atividade distribuída eleva um nível; isca web entra em triagem prioritária"
	if u.route != "" && level == 1 {
		c.Decision += " e priorizar triagem da isca"
	}
	if level > 0 {
		duration := []time.Duration{0, t.Medium, t.High, t.Critical}[level]
		c.Action = &Action{ID: c.ID, Scope: u.key.Origin, Accounts: accountNames(u.baitAccounts), Seconds: int64(duration / time.Second), Status: "proposta", Recommendation: []string{"", "limitação recomendada", "contenção temporária de contas-isca na simulação", "contenção temporária de contas-isca na simulação; revisão humana recomendada"}[level]}
	}
	return c
}
func accountNames(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
func firstIDs(m map[string]string, n int) []string {
	keys := sortedKeys(m)
	ids := make([]string, 0, n)
	for _, k := range keys[:n] {
		ids = append(ids, m[k])
	}
	return ids
}

func run(input []Event, policy policy, ttl TTL, executor Executor) []Card {
	cache := map[replay.Key]*unitState{}
	links := map[linkKey]*evidence{}
	byLink := map[linkKey]map[*unitState]bool{}
	// Portal is the monitored authentication service for this exercise.
	for _, e := range input {
		if e.Kind == Auth && e.Service != "portal" {
			continue
		}
		k := replay.Key{Start: e.Time.Truncate(Window), Origin: e.Source, Service: "portal"}
		u := cache[k]
		if u == nil {
			u = &unitState{key: k, first: e.Time, accounts: map[string]string{}, routes: map[string]string{}, services: map[string]string{}, baitAccounts: map[string]bool{}}
			cache[k] = u
		}
		u.services[e.Service] = e.ID
		if e.Kind == Auth && e.Result == events.Rejected {
			u.rejections = append(u.rejections, e.ID)
			if len(u.accounts) < 3 {
				if _, ok := u.accounts[e.Account]; !ok {
					u.accounts[e.Account] = e.ID
				}
			}
		}
		if IsAccount(e.Account) && e.Result != events.Technical {
			if u.baitAccount == "" {
				u.baitAccount = e.ID
			}
			u.baitAccounts[e.Account] = true
		}
		if e.Kind == SMB {
			u.smbCount++
			if u.smbID == "" {
				u.smbID = e.ID
			}
		}
		if e.Kind == Web {
			u.webCount++
			if u.route == "" {
				u.route = e.ID
			}
			if _, ok := u.routes[e.Route]; !ok {
				u.routes[e.Route] = e.ID
			}
		}
		markAlert(u, policy, ttl, e.Time)
		if (e.Kind != Web && e.Kind != SMB) || !IsAccount(e.Account) {
			continue
		}
		link := linkKey{k.Start, e.Account}
		cross := links[link]
		if cross == nil {
			cross = &evidence{sources: map[string]bool{}}
			links[link] = cross
			byLink[link] = map[*unitState]bool{}
		}
		if e.Kind == Web && !cross.web || e.Kind == SMB && !cross.smb || len(cross.sources) < 2 && !cross.sources[e.Source] {
			cross.ids = append(cross.ids, e.ID)
		}
		cross.web = cross.web || e.Kind == Web
		cross.smb = cross.smb || e.Kind == SMB
		if len(cross.sources) < 2 {
			cross.sources[e.Source] = true
		}
		if !byLink[link][u] {
			byLink[link][u] = true
			inherit(u, cross, policy, ttl, e.Time)
		}
		if len(cross.ids) > 0 && cross.ids[len(cross.ids)-1] == e.ID {
			for linked := range byLink[link] {
				inherit(linked, cross, policy, ttl, e.Time)
			}
		}
	}
	ordered := make([]*unitState, 0, len(cache))
	for _, u := range cache {
		ordered = append(ordered, u)
	}
	sort.Slice(ordered, func(i, j int) bool {
		a, b := ordered[i].key, ordered[j].key
		if a.Start.Equal(b.Start) {
			return a.Origin < b.Origin
		}
		return a.Start.Before(b.Start)
	})
	byUnit := map[replay.Key][]Event{}
	for _, e := range input {
		if e.Kind == Auth && e.Service == "portal" && e.Result != events.Technical {
			key := replay.Key{Start: e.Time.Truncate(Window), Origin: e.Source, Service: "portal"}
			byUnit[key] = append(byUnit[key], e)
		}
	}
	cards := make([]Card, 0, len(ordered))
	for _, u := range ordered {
		c := policy.Decide(u, ttl)
		c.Alert = u.alert
		c.AlertReason = u.alertReason
		if c.Alert != nil {
			seconds := c.Alert.Sub(u.first).Seconds()
			c.AlertSeconds = &seconds
		}
		// The analyst reviews the complete window at close, then explicitly requests simulation.
		if executor != nil && c.Alert != nil && c.Action != nil && len(c.Action.Accounts) > 0 && (c.Level == "alto" || c.Level == "crítico") {
			action := executor.Apply(*c.Action, c.End)
			c.Action = &action
			if action.AppliedAt != nil {
				delta := action.AppliedAt.Sub(u.first).Seconds()
				c.ContainmentSeconds = &delta
				for at := c.End; at.Before(*action.ExpiresAt); at = at.Add(Window) {
					key := replay.Key{Start: at, Origin: u.key.Origin, Service: "portal"}
					for _, e := range byUnit[key] {
						if e.Time.Before(*action.ExpiresAt) && u.baitAccounts[e.Account] {
							c.Affected = append(c.Affected, e.ID)
						}
					}
				}
			}
		}
		cards = append(cards, c)
	}
	return cards
}

func inherit(u *unitState, e *evidence, p policy, t TTL, now time.Time) {
	if e.web && e.smb && len(u.correlation) == 0 {
		u.correlation = append([]string(nil), e.ids...)
	}
	if len(e.sources) >= 2 && len(u.distributed) == 0 {
		u.distributed = append([]string(nil), e.ids...)
	}
	markAlert(u, p, t, now)
}
func markAlert(u *unitState, p policy, t TTL, now time.Time) {
	if u.alert != nil {
		return
	}
	switch {
	case u.route != "":
		u.alertReason = "rota-isca requer triagem prioritária"
	case p.Decide(u, t).Score >= 40:
		u.alertReason = "escore alcançou o limiar de alerta de 40 pontos"
	default:
		return
	}
	u.alert = &now
}
