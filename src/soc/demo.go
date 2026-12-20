package soc

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Delay struct {
	slots     chan struct{}
	mu        sync.Mutex
	remaining time.Duration
	step      time.Duration
	wait      func(context.Context, time.Duration) error
}

func NewDelay(concurrency int, total, step time.Duration, wait func(context.Context, time.Duration) error) *Delay {
	return &Delay{slots: make(chan struct{}, concurrency), remaining: total, step: step, wait: wait}
}
func (d *Delay) Simulate(ctx context.Context) (string, time.Duration) {
	if ctx.Err() != nil {
		return "cancelado", 0
	}
	select {
	case d.slots <- struct{}{}:
		defer func() { <-d.slots }()
	default:
		return "limite_concorrencia", 0
	}
	d.mu.Lock()
	if d.step <= 0 || d.remaining < d.step {
		d.mu.Unlock()
		return "orcamento_esgotado", 0
	}
	d.remaining -= d.step
	d.mu.Unlock()
	if d.wait(ctx, d.step) != nil {
		return "cancelado", d.step
	}
	return "atraso_simulado", d.step
}

type Observation struct {
	Time              time.Time `json:"timestamp"`
	Route             string    `json:"rota"`
	Source            string    `json:"origem"`
	Agent             string    `json:"agente"`
	Kind              string    `json:"tipo"`
	DelayState        string    `json:"estado_atraso"`
	DelayMilliseconds int64     `json:"atraso_virtual_ms"`
}
type Count struct {
	Start time.Time `json:"inicio_utc"`
	Route string    `json:"rota"`
	Count int       `json:"contagem_retida"`
}
type Demo struct {
	Host           string
	Clock          func() time.Time
	Delay          *Delay
	ShowSimulation bool
	mu             sync.Mutex
	log            []Observation
}

const maxObservations = 128
const retention = 15 * time.Minute

func (d *Demo) prune(now time.Time) {
	retained := d.log[:0]
	for _, observation := range d.log {
		if observation.Time.After(now.Add(-retention)) {
			retained = append(retained, observation)
		}
	}
	clear(d.log[len(retained):])
	d.log = retained
}
func (d *Demo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(host).IsLoopback() || r.Host != d.Host {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if r.URL.Path == "/status" && !r.URL.IsAbs() {
		d.status(w)
		return
	}
	if !IsRoute(r.URL.Path) || r.URL.EscapedPath() != r.URL.Path || r.URL.IsAbs() {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	state, delay := d.Delay.Simulate(r.Context())
	d.mu.Lock()
	now := d.Clock().UTC()
	d.prune(now)
	if len(d.log) >= maxObservations {
		copy(d.log, d.log[1:])
		d.log = d.log[:maxObservations-1]
	}
	source := "loopback-v6"
	if net.ParseIP(host).To4() != nil {
		source = "loopback-v4"
	}
	obs := Observation{now, r.URL.Path, source, agentClass(r.UserAgent()), Web, state, delay.Milliseconds()}
	d.log = append(d.log, obs)
	d.mu.Unlock()
	w.WriteHeader(http.StatusNotFound)
	_ = json.NewEncoder(w).Encode(struct {
		Message string `json:"mensagem"`
	}{"Isca local inerte; sinal enviado à triagem local."})
}
func agentClass(input string) string {
	if len(input) > 96 {
		input = input[:96]
	}
	input = strings.ToLower(input)
	for _, product := range []string{"curl", "mozilla", "wget", "golang"} {
		if strings.HasPrefix(input, product+"/") {
			return product
		}
	}
	return "outro"
}
func (d *Demo) status(w http.ResponseWriter) {
	d.mu.Lock()
	now := d.Clock().UTC()
	d.prune(now)
	log := append([]Observation{}, d.log...)
	d.mu.Unlock()
	counts := []Count{}
	type key struct {
		start time.Time
		route string
	}
	indices := map[key]int{}
	for _, obs := range log {
		k := key{obs.Time.Truncate(Window), obs.Route}
		i, ok := indices[k]
		if !ok {
			i = len(counts)
			indices[k] = i
			counts = append(counts, Count{k.start, k.route, 0})
		}
		counts[i].Count++
	}
	result := struct {
		Log        []Observation `json:"observacoes"`
		Counts     []Count       `json:"contagens"`
		Simulation []Action      `json:"visualizacao_ttl_opcional,omitempty"`
	}{Log: log, Counts: counts}
	if d.ShowSimulation {
		m := NewMemory()
		a := m.Apply(Action{ID: "demonstracao", Scope: "alias-demo", Seconds: 60, Status: "proposta", Recommendation: "contenção simulada sem efeito no HTTP"}, now)
		expired, _ := m.Status(a.ID, *a.ExpiresAt)
		result.Simulation = []Action{a, expired}
	}
	_ = json.NewEncoder(w).Encode(result)
}

type limitedListener struct {
	net.Listener
	slots chan struct{}
	done  chan struct{}
	once  sync.Once
}

func (l *limitedListener) Accept() (net.Conn, error) {
	select {
	case l.slots <- struct{}{}:
	case <-l.done:
		return nil, net.ErrClosed
	}
	c, err := l.Listener.Accept()
	if err != nil {
		<-l.slots
		return nil, err
	}
	return &limitedConn{Conn: c, release: func() { <-l.slots }}, nil
}
func (l *limitedListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return l.Listener.Close()
}

type limitedConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *limitedConn) Close() error { err := c.Conn.Close(); c.once.Do(c.release); return err }

func Serve(ctx context.Context, port int, show bool, out func(string)) error {
	if port < 0 || port > 65535 {
		return fmt.Errorf("porta inválida")
	}
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	bounded := &limitedListener{Listener: listener, slots: make(chan struct{}, 16), done: make(chan struct{})}
	defer bounded.Close()
	demo := &Demo{Host: listener.Addr().String(), Clock: time.Now, ShowSimulation: show, Delay: NewDelay(4, 2*time.Second, 25*time.Millisecond,
		func(ctx context.Context, _ time.Duration) error { return ctx.Err() })}
	purgeCtx, cancelPurge := context.WithCancel(ctx)
	defer cancelPurge()
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-purgeCtx.Done():
				return
			case <-ticker.C:
				demo.mu.Lock()
				demo.prune(demo.Clock().UTC())
				demo.mu.Unlock()
			}
		}
	}()
	srv := &http.Server{Handler: demo, ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 2 * time.Second, MaxHeaderBytes: 4096}
	srv.SetKeepAlivesEnabled(false)
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	out(listener.Addr().String())
	err = srv.Serve(bounded)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}
