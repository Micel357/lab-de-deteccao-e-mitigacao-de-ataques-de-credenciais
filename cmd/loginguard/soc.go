package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"loginguardlab/src/events"
	"loginguardlab/src/soc"
)

func runSOC(args []string, out, diagnostics io.Writer) error {
	name := args[0]
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(diagnostics)
	if name == "demo" {
		port := fs.Int("port", 8080, "porta HTTP de loopback; 0 seleciona uma porta livre")
		show := fs.Bool("show-simulation", false, "mostrar contenção simulada e expiração em /status")
		if err := fs.Parse(args[1:]); err != nil {
			return help(err)
		}
		if fs.NArg() != 0 {
			return fmt.Errorf("use demo -h")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return soc.Serve(ctx, *port, *show, func(address string) { fmt.Fprintln(out, "http://"+address) })
	}
	authPath := fs.String("events", "data/fixtures/eventos-soc.jsonl", "eventos de autenticação")
	decoyPath := fs.String("decoys", "data/fixtures/iscas.jsonl", "eventos de iscas")
	truthPath := fs.String("truth", "", "gabarito da missão; opcional")
	format := fs.String("format", "text", "text, json ou html")
	simulate := fs.Bool("simulate", false, "executar a etapa de contenção simulada em memória")
	ttl := soc.DefaultTTL()
	fs.DurationVar(&ttl.Medium, "ttl-medium", ttl.Medium, "duração sugerida para médio")
	fs.DurationVar(&ttl.High, "ttl-high", ttl.High, "duração para alto")
	fs.DurationVar(&ttl.Critical, "ttl-critical", ttl.Critical, "duração para crítico")
	if err := fs.Parse(args[1:]); err != nil {
		return help(err)
	}
	if fs.NArg() != 0 || !ttl.Valid() || ttl.Medium%time.Second != 0 || ttl.High%time.Second != 0 || ttl.Critical%time.Second != 0 || (*format != "text" && *format != "json" && *format != "html") {
		return fmt.Errorf("opções inválidas; use mission -h")
	}
	authFile, err := openSOCInput(*authPath, 16<<20)
	if err != nil {
		return err
	}
	defer authFile.Close()
	auth, err := events.Read(authFile.Reader)
	if err != nil {
		return err
	}
	if authFile.Reader.N == 0 {
		return fmt.Errorf("eventos excedem 16 MiB")
	}
	decoys, err := openSOCInput(*decoyPath, 16<<20)
	if err != nil {
		return err
	}
	defer decoys.Close()
	timeline, err := soc.Read(decoys.Reader, auth)
	if err != nil {
		return err
	}
	if decoys.Reader.N == 0 {
		return fmt.Errorf("iscas excedem 16 MiB")
	}
	var truthFile *socInput
	var truth io.Reader
	if *truthPath != "" {
		truthFile, err = openSOCInput(*truthPath, 4<<20)
		if err != nil {
			return err
		}
		defer truthFile.Close()
		truth = truthFile.Reader
	}
	var executor soc.Executor
	if *simulate {
		executor = soc.NewMemory()
	}
	report, err := soc.Compare(timeline, auth, truth, ttl, executor)
	if err != nil {
		return err
	}
	if truthFile != nil && truthFile.Reader.N == 0 {
		return fmt.Errorf("gabarito excede 4 MiB")
	}
	switch *format {
	case "json":
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	case "html":
		return soc.WriteHTML(out, report)
	default:
		return soc.WriteText(out, report)
	}
}
func help(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

type socInput struct {
	*os.File
	Reader *io.LimitedReader
}

func openSOCInput(path string, max int64) (*socInput, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > max {
		return nil, fmt.Errorf("entrada deve ser arquivo regular de até %d MiB", max>>20)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(info, actual) {
		f.Close()
		return nil, fmt.Errorf("entrada mudou durante a abertura")
	}
	return &socInput{File: f, Reader: &io.LimitedReader{R: f, N: max + 1}}, nil
}
