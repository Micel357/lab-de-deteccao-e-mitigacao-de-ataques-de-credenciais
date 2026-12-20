package soc

import (
	"bytes"
	"fmt"
	"html/template"
	"io"
	"time"

	"loginguardlab/src/evaluation"
)

func WriteText(w io.Writer, r Report) error {
	var b bytes.Buffer
	fmt.Fprintf(&b, "LoginGuard Lab | Missão SOC | %d eventos | %d unidades UTC\n", len(r.Timeline), len(r.Cards))
	if r.Metrics != nil {
		writeScore(&b, "A", r.Metrics.A)
		writeScore(&b, "Adaptativa", r.Metrics.B)
	}
	for _, task := range r.Mission {
		fmt.Fprintln(&b, "- "+task)
	}
	for i, c := range r.Cards {
		a := r.Reference[i]
		fmt.Fprintf(&b, "\n%s | %s a %s | origem %s | serviços %v | rotas %v\n", c.ID, c.Start.Format(time.RFC3339), c.End.Format(time.RFC3339), c.Origin, c.Services, c.Routes)
		fmt.Fprintf(&b, "  A | rejeições %d | erros técnicos %d | detecção %s | contenção simulada %s\n", a.Rejections, a.Technical, seconds(a.AlertSeconds), seconds(a.ContainmentSeconds))
		fmt.Fprintf(&b, "  Adaptativa | %s | escore %d | %s | detecção %s | contenção simulada %s\n", c.Level, c.Score, c.Decision, seconds(c.AlertSeconds), seconds(c.ContainmentSeconds))
		fmt.Fprintf(&b, "  Critério | %s | web %d | SMB %d\n", c.Reason, c.WebCount, c.SMBCount)
		if c.AlertReason != "" {
			fmt.Fprintln(&b, "  Primeiro alerta | "+c.AlertReason)
		}
		for _, s := range c.Signals {
			fmt.Fprintf(&b, "  +%d | %s | %v\n", s.Weight, s.Name, s.Evidence)
		}
		if c.Action != nil {
			fmt.Fprintf(&b, "  %s | %s | %d s | %d eventos abrangidos\n", c.Action.Recommendation, c.Action.Status, c.Action.Seconds, len(c.Affected))
			if len(c.Action.Accounts) > 0 {
				fmt.Fprintf(&b, "  Contas-isca no escopo %v\n", c.Action.Accounts)
			}
			if c.Action.ExpiresAt != nil {
				fmt.Fprintf(&b, "  Expiração simulada %s\n", c.Action.ExpiresAt.Format(time.RFC3339))
			}
		}
	}
	_, err := b.WriteTo(w)
	return err
}
func writeScore(w io.Writer, name string, s evaluation.Score) {
	fmt.Fprintf(w, "%s | VP %d | FP %d | FN %d | VN %d | eventos legítimos abrangidos %d\n", name, s.TP, s.FP, s.FN, s.TN, s.LegitimateAffected)
}
func seconds(s *float64) string {
	if s == nil {
		return "—"
	}
	return fmt.Sprintf("%g s", *s)
}

var panel = template.Must(template.New("painel").Funcs(template.FuncMap{"seconds": seconds}).Parse(`<!doctype html>
<html lang="pt-BR"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">
<title>LoginGuard Lab · Missão SOC</title>
<style>body{font:1rem system-ui;background:#f4f7f7;color:#132b2d;max-width:75rem;margin:2rem auto;padding:0 1rem} section{background:white;padding:1rem;margin:1rem 0;border:1px solid #c6d4d4;border-radius:.5rem} table{border-collapse:collapse;width:100%}td,th{text-align:left;padding:.6rem;border-bottom:1px solid #c6d4d4} h1,h2,h3{line-height:1.15} .t{overflow:auto}</style>
<h1>LoginGuard Lab · Missão SOC</h1>
<p>{{len .Timeline}} eventos · {{len .Cards}} unidades · UTC · replay offline</p>
{{with .Metrics}}<section><h2>Comparação</h2><div class="t"><table><thead><tr><th>Política</th><th>VP</th><th>FP</th><th>FN</th><th>VN</th><th>Eventos legítimos abrangidos</th></tr></thead><tbody>
<tr><th>A</th><td>{{.A.TP}}</td><td>{{.A.FP}}</td><td>{{.A.FN}}</td><td>{{.A.TN}}</td><td>{{.A.LegitimateAffected}}</td></tr>
<tr><th>Adaptativa</th><td>{{.B.TP}}</td><td>{{.B.FP}}</td><td>{{.B.FN}}</td><td>{{.B.TN}}</td><td>{{.B.LegitimateAffected}}</td></tr></tbody></table></div>
<p>VP: verdadeiros positivos; FP: falsos positivos; FN: falsos negativos; VN: verdadeiros negativos. A unidade é origem, serviço de referência e janela UTC de cinco minutos.</p></section>{{end}}
<section><h2>Política A por unidade</h2><div class="t"><table><thead><tr><th>Janela UTC</th><th>Origem</th><th>Rejeições</th><th>Erros técnicos</th><th>Detecção</th><th>Contenção simulada</th></tr></thead><tbody>
{{range .Reference}}<tr><td>{{.Key.Start}}</td><td>{{.Key.Origin}}</td><td>{{.Rejections}}</td><td>{{.Technical}}</td><td>{{seconds .AlertSeconds}}</td><td>{{seconds .ContainmentSeconds}}</td></tr>{{end}}</tbody></table></div></section>
<section><h2>Cartões da política adaptativa</h2>
{{range .Cards}}<article><h3>{{.Origin}} · {{.Level}} · {{.Score}} pontos</h3>
<p>{{.ID}} · {{.Start}} a {{.End}} · serviços {{.Services}} · rotas {{.Routes}}</p>
<p>{{.Decision}}. {{.Reason}}. {{.AlertReason}}</p><p>Detecção {{seconds .AlertSeconds}} · Contenção simulada {{seconds .ContainmentSeconds}}</p>
<ul>{{range .Signals}}<li>+{{.Weight}} · {{.Name}} · {{.Evidence}}</li>{{end}}</ul>
{{with .Action}}<p>{{.Recommendation}} · {{.Status}} · {{.Seconds}} s{{with .ExpiresAt}} · expira em {{.}}{{end}}</p>{{end}}</article>{{end}}</section>
<section><h2>Linha do tempo</h2><div class="t"><table><thead><tr><th>UTC</th><th>ID</th><th>Origem</th><th>Serviço</th><th>Evento</th></tr></thead><tbody>
{{range .Timeline}}<tr><td>{{.Time}}</td><td>{{.ID}}</td><td>{{.Source}}</td><td>{{.Service}}</td><td>{{.Kind}} {{.Result}} {{.Route}} {{.File}}</td></tr>{{end}}</tbody></table></div></section>
<section><h2>Missão do analista</h2><ol>{{range .Mission}}<li>{{.}}</li>{{end}}</ol></section></html>`))

func WriteHTML(w io.Writer, r Report) error { return panel.Execute(w, r) }
