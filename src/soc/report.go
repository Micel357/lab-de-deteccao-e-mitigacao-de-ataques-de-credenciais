package soc

import (
	"fmt"
	"io"

	"loginguardlab/src/evaluation"
	"loginguardlab/src/events"
	"loginguardlab/src/replay"
)

type Reference struct {
	Key                replay.Key      `json:"unidade"`
	Decision           replay.Decision `json:"decisao"`
	AlertSeconds       *float64        `json:"deteccao_segundos"`
	ContainmentSeconds *float64        `json:"contencao_simulada_segundos"`
	Rejections         int             `json:"rejeicoes"`
	Technical          int             `json:"erros_tecnicos"`
}
type Report struct {
	Version   int                `json:"versao_esquema"`
	Timeline  []Event            `json:"linha_do_tempo"`
	Reference []Reference        `json:"politica_a"`
	Cards     []Card             `json:"politica_adaptativa"`
	Metrics   *evaluation.Report `json:"avaliacao,omitempty"`
	Mission   []string           `json:"missao_soc"`
}

func Compare(input []Event, auth []events.Event, truth io.Reader, ttl TTL, executor Executor) (Report, error) {
	report := Report{Version: 2, Timeline: input, Reference: []Reference{}, Cards: run(input, Adaptive{}, ttl, executor), Mission: []string{
		"Localize a primeira anomalia e identifique a janela UTC e a rota.",
		"Cruze os IDs das evidências web e SMB pelo alias sintético e identifique as origens envolvidas.",
		"Justifique a severidade, considere a filial compartilhada e declare os limites da evidência.",
		"Decida se recomendaria contenção temporária, identifique o escopo e confira a expiração simulada.",
	}}
	byKey := map[replay.Key]replay.Unit{}
	for _, u := range replay.Run(auth) {
		if u.Service != "portal" {
			return Report{}, fmt.Errorf("missão SOC aceita autenticação do serviço portal; use compare para os demais serviços")
		}
		byKey[u.Key] = u
	}
	units := make([]replay.Unit, 0, len(report.Cards))
	for _, c := range report.Cards {
		u, ok := byKey[c.Key]
		if !ok {
			u.Key = c.Key
			u.FirstEvent = c.First
		}
		u.FirstEvent = c.First
		ref := Reference{Key: c.Key, Decision: u.A, Rejections: u.Rejections, Technical: u.Technical}
		if u.A.AlertAt != nil {
			delta := u.A.AlertAt.Sub(u.FirstEvent).Seconds()
			ref.AlertSeconds = &delta
			if u.A.Action != nil && executor != nil {
				ref.ContainmentSeconds = &delta
			}
		}
		if !ok {
			ref.Decision.Reason = "unidade sem eventos de autenticação"
		}
		report.Reference = append(report.Reference, ref)
		u.B = replay.Decision{AlertAt: c.Alert, Reason: c.Reason}
		if executor == nil {
			u.A.Action = nil
		}
		if c.Action != nil && c.Action.AppliedAt != nil {
			u.B.Action = &replay.Action{EventIDs: c.Affected}
		}
		units = append(units, u)
	}
	if truth != nil {
		metrics, err := evaluation.EvaluateTimeline(truth, units)
		if err != nil {
			return Report{}, err
		}
		for i := range metrics.AlertTiming {
			metrics.AlertTiming[i].B = report.Cards[i].AlertSeconds
		}
		report.Metrics = &metrics
	}
	return report, nil
}
