package power

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nico3012/containeros/internal/mount"
)

const DefaultPort = 8888

// Action represents a requested host power action.
type Action string

const (
	ActionNone     Action = ""
	ActionReboot   Action = "reboot"
	ActionPowerOff Action = "poweroff"
)

// StorageMode represents the storage mode chosen in the :8888 setup UI.
type StorageMode string

const (
	ModeRAM    StorageMode = "ram"
	ModeMount  StorageMode = "mount"
	ModeFormat StorageMode = "format"
)

// SetupChoice is submitted by the user via POST /api/setup.
type SetupChoice struct {
	Mode   StorageMode `json:"mode"`
	Device string      `json:"device"`
}

// Server serves the Docker-independent setup & power control web UI on :8888.
type Server struct {
	hostname    string
	serverIP    string
	startedAt   time.Time
	listDevices func() []mount.BlockDevice
	onSetup     func(SetupChoice) error
	onAction    func(Action)
	actionOnce  sync.Once

	mu          sync.RWMutex
	phase       string // "setup", "starting", "ready", "error"
	storageDesc string
	statusMsg   string
}

// NewServer creates a setup & power control HTTP server.
func NewServer(
	hostname, serverIP string,
	listDevices func() []mount.BlockDevice,
	onSetup func(SetupChoice) error,
	onAction func(Action),
) *Server {
	return &Server{
		hostname:    hostname,
		serverIP:    serverIP,
		startedAt:   time.Now(),
		listDevices: listDevices,
		onSetup:     onSetup,
		onAction:    onAction,
		phase:       "setup",
	}
}

// SetPhase updates the displayed status phase and message.
func (s *Server) SetPhase(phase, storageDesc, statusMsg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.phase = phase
	if storageDesc != "" {
		s.storageDesc = storageDesc
	}
	s.statusMsg = statusMsg
}

// Handler returns the HTTP handler for the setup/power UI and API endpoints.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/setup", s.handleSetup)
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
		log.Printf("[panel] setup & power UI listening on http://%s%s/", s.serverIP, addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("[panel] server error: %v", err)
		}
	}()

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	resp := map[string]any{
		"phase":       s.phase,
		"storageDesc": s.storageDesc,
		"statusMsg":   s.statusMsg,
		"uptime":      time.Since(s.startedAt).Round(time.Second).String(),
	}
	s.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	s.mu.Lock()
	if s.phase != "setup" {
		phase := s.phase
		s.mu.Unlock()
		http.Error(w, fmt.Sprintf("setup already completed (phase=%s)", phase), http.StatusConflict)
		return
	}
	s.mu.Unlock()

	var choice SetupChoice
	if err := json.NewDecoder(r.Body).Decode(&choice); err != nil {
		http.Error(w, "invalid JSON payload", http.StatusBadRequest)
		return
	}
	choice.Device = strings.TrimSpace(choice.Device)

	switch choice.Mode {
	case ModeRAM:
	case ModeMount, ModeFormat:
		if choice.Device == "" {
			http.Error(w, "Bitte einen Geraetepfad angeben (z.B. /dev/nvme0n1)", http.StatusBadRequest)
			return
		}
	default:
		http.Error(w, "ungueltiger Modus", http.StatusBadRequest)
		return
	}

	if s.onSetup != nil {
		if err := s.onSetup(choice); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	desc := "RAM-Modus (tmpfs)"
	if choice.Mode == ModeMount || choice.Mode == ModeFormat {
		desc = fmt.Sprintf("Persistent: %s (ext4)", choice.Device)
	}
	s.SetPhase("starting", desc, "Speicher eingebunden. Docker & Web-Terminal starten...")

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":  "starting",
		"storage": desc,
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	var devs []mount.BlockDevice
	if s.listDevices != nil {
		devs = s.listDevices()
	}

	s.mu.RLock()
	data := map[string]any{
		"Hostname":    s.hostname,
		"IP":          s.serverIP,
		"Uptime":      time.Since(s.startedAt).Round(time.Second).String(),
		"Phase":       s.phase,
		"StorageDesc": s.storageDesc,
		"StatusMsg":   s.statusMsg,
		"Devices":     devs,
	}
	s.mu.RUnlock()

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = indexTmpl.Execute(w, data)
}

func (s *Server) handleAction(w http.ResponseWriter, r *http.Request, act Action) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusAccepted)
	_, _ = fmt.Fprintf(w, "ContainerOS: %s wird ausgefuehrt...\n", act)

	s.actionOnce.Do(func() {
		log.Printf("[power] received %s request from %s", act, r.RemoteAddr)
		if s.onAction != nil {
			go func() {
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
  <title>ContainerOS Control Panel</title>
  <style>
    body { font-family: system-ui, -apple-system, sans-serif; background: #0f172a; color: #e2e8f0; display: flex; justify-content: center; align-items: center; min-height: 100vh; margin: 0; padding: 1rem; box-sizing: border-box; }
    .card { background: #1e293b; border: 1px solid #334155; border-radius: 12px; padding: 2rem; width: 100%; max-width: 480px; box-shadow: 0 10px 25px rgba(0,0,0,.4); }
    h1 { margin: 0 0 .25rem; font-size: 1.4rem; }
    h2 { margin: 1.25rem 0 .6rem; font-size: 1.05rem; color: #cbd5e1; }
    .meta { color: #94a3b8; font-size: .88rem; margin-bottom: 1.25rem; }
    .box { background: #0f172a; border: 1px solid #334155; border-radius: 8px; padding: .9rem 1rem; margin-bottom: 1rem; font-size: .9rem; }
    .chips { display: flex; flex-wrap: wrap; gap: .4rem; margin-top: .4rem; }
    .chip { background: #334155; color: #e2e8f0; border: 0; border-radius: 6px; padding: .3rem .6rem; font-family: monospace; font-size: .82rem; cursor: pointer; }
    .chip:hover { background: #475569; }
    label.opt { display: block; margin: .5rem 0; cursor: pointer; font-size: .92rem; }
    input[type=text] { width: 100%; box-sizing: border-box; padding: .6rem .75rem; border-radius: 6px; border: 1px solid #475569; background: #0f172a; color: #f8fafc; font-family: monospace; font-size: .95rem; margin: .5rem 0 1rem; }
    .btns { display: flex; gap: .75rem; margin-top: 1rem; }
    button.act { flex: 1; padding: .8rem 1rem; border: 0; border-radius: 8px; font-size: .95rem; font-weight: 600; cursor: pointer; color: #fff; }
    .start { width: 100%; background: #2563eb; padding: .85rem; border: 0; border-radius: 8px; font-size: 1rem; font-weight: 600; cursor: pointer; color: #fff; }
    .start:hover { background: #1d4ed8; }
    .start:disabled { opacity: .6; cursor: wait; }
    .reboot { background: #d97706; }
    .reboot:hover { background: #b45309; }
    .poweroff { background: #dc2626; }
    .poweroff:hover { background: #b91c1c; }
    .link { display: block; text-align: center; margin: 1rem 0; padding: .75rem; background: #0ea5e9; color: #0f172a; border-radius: 8px; text-decoration: none; font-weight: 600; }
    .link:hover { background: #38bdf8; }
    .err { color: #f87171; margin-top: .75rem; font-size: .9rem; white-space: pre-wrap; }
    .ok { color: #34d399; }
    .warn { color: #fbbf24; font-size: .85rem; }
    hr { border: 0; border-top: 1px solid #334155; margin: 1.5rem 0 1rem; }
    #status { margin-top: .8rem; font-size: .9rem; color: #fbbf24; min-height: 1.2em; text-align: center; }
  </style>
</head>
<body>
  <div class="card">
    <h1>ContainerOS</h1>
    <div class="meta">{{.Hostname}} &middot; {{.IP}} &middot; Uptime: {{.Uptime}}</div>

    {{if eq .Phase "setup"}}
      <h2>Speicher-Konfiguration</h2>
      <div class="box">
        <div>Erkannte Block-Geraete (<code>/sys/block</code>):</div>
        {{if .Devices}}
          <div class="chips">
            {{range .Devices}}
              <button type="button" class="chip" onclick="pickDev('{{.Path}}')">{{.Path}} ({{.Size}}{{if .Model}} &middot; {{.Model}}{{end}})</button>
            {{end}}
          </div>
        {{else}}
          <div class="warn" style="margin-top:.35rem">Keine Block-Geraete gefunden (nur RAM-Modus verfuegbar).</div>
        {{end}}
      </div>

      <label class="opt"><input type="radio" name="mode" value="mount" checked onchange="toggleDev()"> Festplatte einbinden (bereits <strong>ext4</strong>, Daten behalten)</label>
      <label class="opt"><input type="radio" name="mode" value="format" onchange="toggleDev()"> Festplatte <strong>neu formatieren</strong> als ext4 <span class="warn">(ALLE Daten werden geloescht!)</span></label>
      <label class="opt"><input type="radio" name="mode" value="ram" onchange="toggleDev()"> Ohne Festplatte starten (nur RAM / tmpfs)</label>

      <div id="devWrap">
        <input id="device" type="text" placeholder="/dev/nvme0n1 oder /dev/sda" value="">
      </div>

      <button id="startBtn" class="start" onclick="submitSetup()">Speicher einrichten &amp; Docker starten</button>
      <div id="setupErr" class="err"></div>
    {{else if eq .Phase "starting"}}
      <div class="box">
        <div><strong>Status:</strong> {{.StatusMsg}}</div>
        <div style="margin-top:.4rem;color:#94a3b8">{{.StorageDesc}}</div>
      </div>
      <script>setTimeout(() => location.reload(), 2500);</script>
    {{else}}
      <div class="box">
        <div class="ok"><strong>Status:</strong> Bereit ({{.StorageDesc}})</div>
        {{if .StatusMsg}}<div style="margin-top:.4rem;color:#f87171">{{.StatusMsg}}</div>{{end}}
      </div>
      <a class="link" href="http://{{.IP}}:7681/" target="_blank">Web-Terminal oeffnen (:7681) &rarr;</a>
    {{end}}

    <hr>
    <div class="btns">
      <button class="act reboot" onclick="trigger('reboot', 'Server wirklich sauber neu starten?')">Reboot</button>
      <button class="act poweroff" onclick="trigger('poweroff', 'Server wirklich sauber ausschalten?')">Power Off</button>
    </div>
    <div id="status"></div>
  </div>
  <script>
    function pickDev(path) {
      const inp = document.getElementById('device');
      if (inp) inp.value = path;
    }
    function toggleDev() {
      const mode = document.querySelector('input[name="mode"]:checked').value;
      document.getElementById('devWrap').style.display = (mode === 'ram') ? 'none' : 'block';
    }
    async function submitSetup() {
      const mode = document.querySelector('input[name="mode"]:checked').value;
      const device = (document.getElementById('device').value || '').trim();
      const errEl = document.getElementById('setupErr');
      errEl.textContent = '';
      if (mode !== 'ram' && !device) {
        errEl.textContent = 'Bitte einen Geraetepfad eingeben (z.B. /dev/nvme0n1).';
        return;
      }
      if (mode === 'format') {
        if (!confirm('ACHTUNG: Alle Daten auf ' + device + ' werden UNWIDERRUFLICH geloescht und als ext4 formatiert! Fortfahren?')) return;
      }
      const btn = document.getElementById('startBtn');
      btn.disabled = true;
      btn.textContent = (mode === 'format') ? 'Formatiere & mounte...' : 'Mounte & starte...';
      try {
        const r = await fetch('/api/setup', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ mode, device })
        });
        if (!r.ok) {
          errEl.textContent = await r.text();
          btn.disabled = false;
          btn.textContent = 'Speicher einrichten & Docker starten';
          return;
        }
        location.reload();
      } catch (e) {
        errEl.textContent = 'Verbindungsfehler: ' + e;
        btn.disabled = false;
        btn.textContent = 'Speicher einrichten & Docker starten';
      }
    }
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
