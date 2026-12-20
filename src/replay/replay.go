package replay

import (
	"sort"
	"time"

	"loginguardlab/src/events"
)

const Window = 5 * time.Minute
const minRejections = 4
const minAccounts = 3

type Key struct {
	Start   time.Time `json:"inicio_utc"`
	Origin  string    `json:"origem"`
	Service string    `json:"servico"`
}

type Action struct {
	Kind     string   `json:"tipo"`
	Accounts []string `json:"contas"`
	EventIDs []string `json:"eventos_abrangidos"`
}

type Decision struct {
	AlertAt *time.Time `json:"primeiro_alerta_utc"`
	Reason  string     `json:"motivo"`
	Action  *Action    `json:"acao_hipotetica"`
}

type Unit struct {
	Key
	FirstEvent       time.Time      `json:"primeiro_evento_utc"`
	Rejections       int            `json:"rejeicoes"`
	RejectedAccounts int            `json:"contas_com_rejeicao"`
	Successes        int            `json:"sucessos"`
	Technical        int            `json:"erros_tecnicos"`
	A                Decision       `json:"politica_a"`
	B                Decision       `json:"politica_b"`
	Events           []events.Event `json:"-"`
}

// Run receives validated events in timestamp and ID order.
func Run(input []events.Event) []Unit {
	index := map[Key]int{}
	units := make([]Unit, 0)
	for _, event := range input {
		key := Key{event.Time.Truncate(Window), event.Origin, event.Service}
		i, found := index[key]
		if !found {
			i = len(units)
			index[key] = i
			units = append(units, Unit{Key: key, FirstEvent: event.Time})
		}
		units[i].Events = append(units[i].Events, event)
	}
	sort.Slice(units, func(i, j int) bool {
		a, b := units[i].Key, units[j].Key
		if !a.Start.Equal(b.Start) {
			return a.Start.Before(b.Start)
		}
		if a.Origin != b.Origin {
			return a.Origin < b.Origin
		}
		return a.Service < b.Service
	})
	for i := range units {
		evaluate(&units[i])
	}
	return units
}

func evaluate(u *Unit) {
	rejected := map[string]int{}
	var bScope map[string]bool
	u.A.Reason = "volume abaixo de quatro rejeições"
	u.B.Reason = "sem combinação de quatro rejeições e três contas distintas"
	for _, event := range u.Events {
		if u.A.Action != nil && event.Result != events.Technical {
			u.A.Action.EventIDs = append(u.A.Action.EventIDs, event.ID)
		}
		if u.B.Action != nil && bScope[event.Account] && event.Result != events.Technical {
			u.B.Action.EventIDs = append(u.B.Action.EventIDs, event.ID)
		}
		switch event.Result {
		case events.Success:
			u.Successes++
		case events.Technical:
			u.Technical++
		case events.Rejected:
			u.Rejections++
			rejected[event.Account]++
			if u.A.AlertAt == nil && u.Rejections >= minRejections {
				u.A = Decision{alertTime(event.Time), "quatro rejeições na origem e no serviço", &Action{
					Kind: "verificacao_adicional_por_origem", Accounts: []string{}, EventIDs: []string{},
				}}
			}
			if u.B.AlertAt == nil && u.Rejections >= minRejections && len(rejected) >= minAccounts {
				u.B = Decision{AlertAt: alertTime(event.Time), Reason: "quatro ou mais rejeições em pelo menos três contas; sem conta com rejeição repetida no disparo"}
				bScope = map[string]bool{}
				accounts := []string{}
				for account, count := range rejected {
					if count >= 2 {
						bScope[account] = true
						accounts = append(accounts, account)
					}
				}
				if len(accounts) > 0 {
					sort.Strings(accounts)
					u.B.Reason = "quatro ou mais rejeições em pelo menos três contas; ação restrita às contas com rejeição repetida no disparo"
					u.B.Action = &Action{"verificacao_adicional_por_conta", accounts, []string{}}
				}
			}
		}
	}
	u.RejectedAccounts = len(rejected)
}

func alertTime(t time.Time) *time.Time { return &t }
