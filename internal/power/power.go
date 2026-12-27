package power

import (
	"context"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"sync"
	"time"
)

const DefaultPort = 8888

// Action represents a requested host power action.
type Action string

const (
	ActionNone     Action = ""
	ActionReboot   Action = "reboot"
	ActionPowerOff Action = "poweroff"
)

// Server serves a minimal, Docker-independent web UI for rebooting or powering off the host.
type Server struct {
	hostname  string
	serverIP  string
	startedAt time.Time
	onAction  func(Action)
	once      sync.Once
}

// NewServer creates a power control HTTP server.
func NewServer(hostname, serverIP string, onAction func(Action)) *Server {
	return &Server{
		hostname:  hostname,
		serverIP:  serverIP,
		startedAt: time.Now(),
		onAction:  onAction,
	}
}

// Handler returns the HTTP handler for the power UI and endpoints.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/reboot", func(w http.ResponseWriter, r *http.Request) {
		s.handleAction(w, r, ActionReboot)
	})
	mux.HandleFunc("/api/poweroff", func(w http.ResponseWriter, r *http.Request) {
		s.handleAction(w, r, ActionPowerOff)
	})
	return mux
}

// Start runs the HTTP server in a background goroutine until ctx is canceled.
func (s *Server) Start(ctx context.Context, addr string) {
	srv := &http.Server{
		Addr:              addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("[power] control web UI listening on http://%s%s/", s.serverIP, addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[power] server error: %v", err)
		}
	}()

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = indexTmpl.Execute(w, map[string]string{
		"Hostname": s.hostname,
		"IP":       s.serverIP,
		"Uptime":   time.Since(s.startedAt).Round(time.Second).String(),
	})
}

func (s *Server) handleAction(w http.ResponseWriter, r *http.Request, act Action) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusAccepted)
	_, _ = fmt.Fprintf(w, "ContainerOS: %s initiated...\n", act)

	s.once.Do(func() {
		log.Printf("[power] received %s request from %s", act, r.RemoteAddr)
		if s.onAction != nil {
			go func() {
				// Brief delay so the HTTP response flushes to the browser.
				time.Sleep(300 * time.Millisecond)
				s.onAction(act)
			}()
		}
	})
}

var indexTmpl = template.Must(template.New("index").Parse(`<!doctype html>
<html lang="de">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>ContainerOS Power Control</title>
  <style>
    body { font-family: system-ui, -apple-system, sans-serif; background: #0f172a; color: #e2e8f0; display: flex; justify-content: center; align-items: center; min-height: 100vh; margin: 0; }
    .card { background: #1e293b; border: 1px solid #334155; border-radius: 12px; padding: 2rem; width: 100%; max-width: 380px; box-shadow: 0 10px 25px rgba(0,0,0,.4); }
    h1 { margin: 0 0 .25rem; font-size: 1.4rem; }
    .meta { color: #94a3b8; font-size: .9rem; margin-bottom: 1.5rem; }
    .btns { display: flex; gap: .75rem; }
    button { flex: 1; padding: .8rem 1rem; border: 0; border-radius: 8px; font-size: 1rem; font-weight: 600; cursor: pointer; color: #fff; }
    .reboot { background: #d97706; }
    .reboot:hover { background: #b45309; }
    .poweroff { background: #dc2626; }
    .poweroff:hover { background: #b91c1c; }
    .link { display: block; text-align: center; margin-top: 1.25rem; color: #38bdf8; text-decoration: none; font-size: .9rem; }
    #status { margin-top: 1rem; font-size: .9rem; color: #fbbf24; min-height: 1.2em; text-align: center; }
  </style>
</head>
<body>
  <div class="card">
    <h1>ContainerOS</h1>
    <div class="meta">{{.Hostname}} &middot; {{.IP}} &middot; Uptime: {{.Uptime}}</div>
    <div class="btns">
      <button class="reboot" onclick="trigger('reboot', 'Server wirklich neu starten?')">Reboot</button>
      <button class="poweroff" onclick="trigger('poweroff', 'Server wirklich ausschalten?')">Power Off</button>
    </div>
    <div id="status"></div>
    <a class="link" href="http://{{.IP}}:7681/" target="_blank">Web-Terminal (:7681) &rarr;</a>
  </div>
  <script>
    async function trigger(action, msg) {
      if (!confirm(msg)) return;
      document.getElementById('status').textContent = action + ' wird ausgefuehrt...';
      try {
        const r = await fetch('/api/' + action, { method: 'POST' });
        document.getElementById('status').textContent = await r.text();
      } catch (e) {
        document.getElementById('status').textContent = 'Befehl gesendet (' + action + ').';
      }
    }
  </script>
</body>
</html>
`))
