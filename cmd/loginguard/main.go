package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"loginguardlab/src/evaluation"
	"loginguardlab/src/events"
	"loginguardlab/src/output"
	"loginguardlab/src/replay"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, out, diagnostics io.Writer) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, err := fmt.Fprintln(out, "Uso: loginguard compare -events eventos.jsonl [-truth gabarito.json] [-format text|json]\n       loginguard mission -h\n       loginguard demo -h")
		return err
	}
	if args[0] == "mission" || args[0] == "demo" {
		return runSOC(args, out, diagnostics)
	}
	if args[0] != "compare" {
		return fmt.Errorf("comando desconhecido; use loginguard -h")
	}
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	fs.SetOutput(diagnostics)
	eventPath := fs.String("events", "", "arquivo local de eventos JSON Lines")
	truthPath := fs.String("truth", "", "arquivo local opcional com o gabarito")
	format := fs.String("format", "text", "formato da saída: text ou json")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *eventPath == "" || fs.NArg() != 0 || (*format != "text" && *format != "json") {
		return fmt.Errorf("uso inválido; veja loginguard compare -h")
	}
	input, err := os.Open(*eventPath)
	if err != nil {
		return err
	}
	defer input.Close()
	records, err := events.Read(input)
	if err != nil {
		return err
	}
	units := replay.Run(records)
	report := output.Report{Schema: 1, WindowSeconds: int(replay.Window.Seconds()), Events: len(records), Units: units}
	if *truthPath != "" {
		truth, err := os.Open(*truthPath)
		if err != nil {
			return err
		}
		defer truth.Close()
		result, err := evaluation.Evaluate(truth, units)
		if err != nil {
			return err
		}
		report.Metrics = &result
	}
	return output.Write(out, *format, report)
}
