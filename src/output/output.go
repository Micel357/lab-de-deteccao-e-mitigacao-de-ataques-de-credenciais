package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"loginguardlab/src/evaluation"
	"loginguardlab/src/replay"
)

type Report struct {
	Schema        int                `json:"versao_esquema"`
	WindowSeconds int                `json:"janela_segundos"`
	Events        int                `json:"total_eventos"`
	Units         []replay.Unit      `json:"unidades"`
	Metrics       *evaluation.Report `json:"avaliacao"`
}

func Write(w io.Writer, format string, r Report) error {
	if format == "json" {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(r)
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "LoginGuard Lab | %d eventos | %d unidades | janelas de %d s UTC\n", r.Events, len(r.Units), r.WindowSeconds)
	for _, unit := range r.Units {
		fmt.Fprintf(&b, "\n%s %s/%s | %d rejeições em %d contas | %d sucessos | %d erros técnicos\n",
			unit.Start.Format(time.RFC3339), unit.Origin, unit.Service, unit.Rejections, unit.RejectedAccounts, unit.Successes, unit.Technical)
		decision(&b, "A", unit.A, unit.FirstEvent)
		decision(&b, "B", unit.B, unit.FirstEvent)
	}
	if r.Metrics != nil {
		fmt.Fprintln(&b, "\nAvaliação pelo gabarito por unidade")
		score(&b, "A", r.Metrics.A)
		score(&b, "B", r.Metrics.B)
	}
	_, err := b.WriteTo(w)
	return err
}

func decision(b *bytes.Buffer, name string, d replay.Decision, first time.Time) {
	if d.AlertAt == nil {
		fmt.Fprintf(b, "  %s sem alerta | %s\n", name, d.Reason)
		return
	}
	fmt.Fprintf(b, "  %s alerta em %s (+%g s) | %s\n", name, d.AlertAt.Format(time.RFC3339Nano), d.AlertAt.Sub(first).Seconds(), d.Reason)
	if d.Action == nil {
		fmt.Fprintln(b, "    sem ação hipotética")
		return
	}
	fmt.Fprintf(b, "    ação hipotética %s | %d eventos abrangidos", d.Action.Kind, len(d.Action.EventIDs))
	if len(d.Action.Accounts) != 0 {
		fmt.Fprintf(b, " | contas %s", strings.Join(d.Action.Accounts, ", "))
	}
	fmt.Fprintln(b)
}

func score(b *bytes.Buffer, name string, s evaluation.Score) {
	fmt.Fprintf(b, "  %s | incidentes detectados %d | falsos positivos %d | falsos negativos %d | verdadeiros negativos %d | eventos legítimos afetados %d\n",
		name, s.TP, s.FP, s.FN, s.TN, s.LegitimateAffected)
}
