package evaluation

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"loginguardlab/src/events"
	"loginguardlab/src/replay"
)

type Label struct {
	Start         string   `json:"inicio_utc"`
	Origin        string   `json:"origem"`
	Service       string   `json:"servico"`
	Incident      *bool    `json:"incidente"`
	LegitimateIDs []string `json:"eventos_legitimos_no_incidente"`
}

type Score struct {
	TP                 int `json:"incidentes_detectados"`
	FP                 int `json:"falsos_positivos"`
	FN                 int `json:"falsos_negativos"`
	TN                 int `json:"verdadeiros_negativos"`
	LegitimateAffected int `json:"eventos_legitimos_afetados"`
}

type Timing struct {
	replay.Key
	Incident bool     `json:"incidente"`
	A        *float64 `json:"a_atraso_segundos"`
	B        *float64 `json:"b_atraso_segundos"`
}

type Report struct {
	A           Score    `json:"politica_a"`
	B           Score    `json:"politica_b"`
	AlertTiming []Timing `json:"tempos_alerta"`
}

func Evaluate(r io.Reader, units []replay.Unit) (Report, error) {
	return evaluate(r, units, false)
}

// EvaluateTimeline allows simulated actions to span multiple labeled units.
func EvaluateTimeline(r io.Reader, units []replay.Unit) (Report, error) {
	return evaluate(r, units, true)
}

func evaluate(r io.Reader, units []replay.Unit, acrossWindows bool) (Report, error) {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	var labels []Label
	if err := d.Decode(&labels); err != nil {
		return Report{}, fmt.Errorf("gabarito inválido: %w", err)
	}
	if err := d.Decode(new(json.RawMessage)); err != io.EOF {
		return Report{}, fmt.Errorf("conteúdo após o gabarito")
	}
	byKey := make(map[replay.Key]Label, len(labels))
	for i, label := range labels {
		start, err := events.ParseTime(label.Start)
		if err != nil || !start.Equal(start.Truncate(replay.Window)) || label.Incident == nil || label.Origin == "" || label.Service == "" || label.LegitimateIDs == nil {
			return Report{}, fmt.Errorf("gabarito: rótulo %d incompleto ou inválido", i+1)
		}
		key := replay.Key{Start: start, Origin: label.Origin, Service: label.Service}
		if _, exists := byKey[key]; exists {
			return Report{}, fmt.Errorf("gabarito: unidade duplicada no rótulo %d", i+1)
		}
		byKey[key] = label
	}
	if len(byKey) != len(units) {
		return Report{}, fmt.Errorf("gabarito deve cobrir exatamente as %d unidades observadas", len(units))
	}
	report := Report{AlertTiming: make([]Timing, 0, len(units))}
	legitByKey := make(map[replay.Key]map[string]bool, len(units))
	allLegitimate := map[string]bool{}
	for _, unit := range units {
		label, found := byKey[unit.Key]
		if !found {
			return Report{}, fmt.Errorf("gabarito: unidade sem rótulo (%s %s %s)", unit.Start.Format(time.RFC3339), unit.Origin, unit.Service)
		}
		legit, err := legitimate(label, unit.Events)
		if err != nil {
			return Report{}, err
		}
		legitByKey[unit.Key] = legit
		if acrossWindows {
			for id := range legit {
				allLegitimate[id] = true
			}
		}
	}
	for _, unit := range units {
		label := byKey[unit.Key]
		legit := legitByKey[unit.Key]
		if acrossWindows {
			legit = allLegitimate
		}
		update(&report.A, unit.A, *label.Incident, legit)
		update(&report.B, unit.B, *label.Incident, legit)
		report.AlertTiming = append(report.AlertTiming, Timing{
			unit.Key, *label.Incident, delay(unit.A.AlertAt, unit.FirstEvent), delay(unit.B.AlertAt, unit.FirstEvent),
		})
	}
	return report, nil
}

func legitimate(label Label, input []events.Event) (map[string]bool, error) {
	auth := map[string]bool{}
	for _, event := range input {
		if event.Result != events.Technical {
			auth[event.ID] = true
		}
	}
	if !*label.Incident {
		if len(label.LegitimateIDs) != 0 {
			return nil, fmt.Errorf("gabarito: unidade benigna deve ter lista de IDs vazia")
		}
		return auth, nil
	}
	legit := map[string]bool{}
	for _, id := range label.LegitimateIDs {
		if !auth[id] || legit[id] {
			return nil, fmt.Errorf("gabarito: ID legítimo repetido, técnico ou fora da unidade")
		}
		legit[id] = true
	}
	return legit, nil
}

func update(score *Score, decision replay.Decision, incident bool, legit map[string]bool) {
	switch {
	case incident && decision.AlertAt != nil:
		score.TP++
	case !incident && decision.AlertAt != nil:
		score.FP++
	case incident:
		score.FN++
	default:
		score.TN++
	}
	if decision.Action != nil {
		for _, id := range decision.Action.EventIDs {
			if legit[id] {
				score.LegitimateAffected++
			}
		}
	}
}

func delay(alert *time.Time, first time.Time) *float64 {
	if alert == nil {
		return nil
	}
	seconds := alert.Sub(first).Seconds()
	return &seconds
}
