package events

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	Success   = "sucesso"
	Rejected  = "rejeicao"
	Technical = "erro_tecnico"
)

type Event struct {
	ID      string
	Time    time.Time
	Origin  string
	Account string
	Service string
	Result  string
}

var token = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
var clock = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

func ParseTime(s string) (time.Time, error) {
	if !clock.MatchString(s) {
		return time.Time{}, fmt.Errorf("timestamp exige RFC3339 com fuso explícito")
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.Year() == 0 || t.UTC().Year() < 1 || t.UTC().Year() > 9999 {
		return time.Time{}, fmt.Errorf("timestamp inválido ou fora do intervalo em UTC")
	}
	return t.UTC(), nil
}

// Read rejects the complete dataset on the first malformed record.
func Read(input io.Reader) ([]Event, error) {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 64*1024)
	var result []Event
	seen := map[string]bool{}
	line := 0
	for scanner.Scan() {
		line++
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" {
			continue
		}
		event, err := parse(raw)
		if err != nil {
			return nil, fmt.Errorf("eventos linha %d: %w", line, err)
		}
		if seen[event.ID] {
			return nil, fmt.Errorf("eventos linha %d: ID duplicado", line)
		}
		seen[event.ID] = true
		result = append(result, event)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("eventos linha %d: leitura falhou: %w", line+1, err)
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("entrada sem eventos")
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Time.Equal(result[j].Time) {
			return result[i].ID < result[j].ID
		}
		return result[i].Time.Before(result[j].Time)
	})
	return result, nil
}

func parse(raw string) (Event, error) {
	d := json.NewDecoder(strings.NewReader(raw))
	open, err := d.Token()
	if err != nil || open != json.Delim('{') {
		return Event{}, fmt.Errorf("esperado um objeto JSON")
	}
	fields := map[string]string{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return Event{}, fmt.Errorf("chave JSON inválida")
		}
		name := key.(string)
		switch name {
		case "id", "timestamp", "origem", "conta", "servico", "resultado":
		default:
			return Event{}, fmt.Errorf("campo desconhecido")
		}
		if _, exists := fields[name]; exists {
			return Event{}, fmt.Errorf("campo %s duplicado", name)
		}
		var value *string
		if err := d.Decode(&value); err != nil || value == nil {
			return Event{}, fmt.Errorf("campo %s deve ser uma string", name)
		}
		fields[name] = *value
	}
	if _, err := d.Token(); err != nil {
		return Event{}, fmt.Errorf("objeto JSON incompleto")
	}
	if _, err := d.Token(); err != io.EOF {
		return Event{}, fmt.Errorf("conteúdo após o objeto JSON")
	}
	for _, field := range []string{"id", "origem", "conta", "servico"} {
		if !token.MatchString(fields[field]) {
			return Event{}, fmt.Errorf("campo %s ausente ou inválido", field)
		}
	}
	t, err := ParseTime(fields["timestamp"])
	if err != nil {
		return Event{}, err
	}
	switch fields["resultado"] {
	case Success, Rejected, Technical:
	default:
		return Event{}, fmt.Errorf("resultado ausente ou desconhecido")
	}
	return Event{fields["id"], t, fields["origem"], fields["conta"], fields["servico"], fields["resultado"]}, nil
}
