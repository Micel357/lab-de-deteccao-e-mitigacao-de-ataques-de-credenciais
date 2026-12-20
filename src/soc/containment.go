package soc

import (
	"fmt"
	"sync"
	"time"
)

type TTL struct{ Medium, High, Critical time.Duration }

func DefaultTTL() TTL { return TTL{time.Minute, 5 * time.Minute, 30 * time.Minute} }
func (t TTL) Valid() bool {
	return t.Medium >= time.Minute && t.Medium <= t.High && t.High <= t.Critical && t.Critical <= 30*time.Minute
}

type Action struct {
	ID             string     `json:"id"`
	Accounts       []string   `json:"contas_isca,omitempty"`
	Scope          string     `json:"escopo"`
	Recommendation string     `json:"proposta"`
	Seconds        int64      `json:"duracao_segundos"`
	Status         string     `json:"estado"`
	AppliedAt      *time.Time `json:"inicio_simulado_utc,omitempty"`
	ExpiresAt      *time.Time `json:"expiracao_utc,omitempty"`
}

type Executor interface {
	Apply(Action, time.Time) Action
}

type Memory struct {
	mu      sync.Mutex
	seen    map[string]Action
	byScope map[string]Action
	history map[string]time.Time
}

func NewMemory() *Memory {
	return &Memory{seen: map[string]Action{}, byScope: map[string]Action{}, history: map[string]time.Time{}}
}

func state(a Action, now time.Time) Action {
	a.Accounts = append([]string(nil), a.Accounts...)
	if a.ExpiresAt != nil && !now.Before(*a.ExpiresAt) {
		a.Status = "expirada (contenção simulada)"
	}
	if a.AppliedAt != nil {
		p := *a.AppliedAt
		a.AppliedAt = &p
	}
	if a.ExpiresAt != nil {
		p := *a.ExpiresAt
		a.ExpiresAt = &p
	}
	return a
}

func (m *Memory) Apply(a Action, now time.Time) Action {
	m.mu.Lock()
	defer m.mu.Unlock()
	if previous, ok := m.seen[a.ID]; ok {
		return state(previous, now)
	}
	if a.Status != "proposta" || a.Seconds < 60 || a.Seconds > 1800 || a.Scope == "" || a.ID == "" {
		return a
	}
	if len(m.seen) >= 2048 {
		a.Status = "revisão humana: limite da simulação"
		return a
	}
	if active, ok := m.byScope[a.Scope]; ok && now.Before(*active.ExpiresAt) {
		a.Status = "revisão humana: contenção simulada já ativa"
		m.seen[a.ID] = a
		return a
	}
	if end, ok := m.history[a.Scope]; ok && now.Before(end.Add(30*time.Minute)) {
		a.Status = "revisão humana: reincidência após expiração"
		m.seen[a.ID] = a
		return a
	}
	a.Accounts = append([]string(nil), a.Accounts...)
	now = now.UTC()
	expires := now.Add(time.Duration(a.Seconds) * time.Second)
	a.AppliedAt = &now
	a.ExpiresAt = &expires
	a.Status = "contenção simulada ativa"
	m.seen[a.ID] = a
	m.byScope[a.Scope] = a
	m.history[a.Scope] = expires
	return state(a, now)
}

func (m *Memory) Status(id string, now time.Time) (Action, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a, ok := m.seen[id]; ok {
		return state(a, now), nil
	}
	return Action{}, fmt.Errorf("ação desconhecida")
}
