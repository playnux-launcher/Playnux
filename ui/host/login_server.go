package host

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/playnux/ui/internal/loginbridge"
)

// loginReportServer is the ephemeral loopback server that receives the login
// report from the script injected into the login window. It owns the listener
// address and the HTTP server lifetime, so the Wails host only has to read the
// report channel and close the server when the login ends.
type loginReportServer struct {
	server   *http.Server
	listener net.Listener
	token    string
	reports  chan loginbridge.Report
}

func startLoginReportServer() (*loginReportServer, error) {
	token, err := randomToken()
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("login server: %w", err)
	}
	reports := make(chan loginbridge.Report, 4)
	server := &http.Server{
		Handler:           loginReportHandler(token, reports),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { _ = server.Serve(listener) }()
	return &loginReportServer{server: server, listener: listener, token: token, reports: reports}, nil
}

// ReportURL is the address the injected script navigates to.
func (s *loginReportServer) ReportURL() string {
	return fmt.Sprintf("http://%s/report", s.listener.Addr().String())
}

// Reports delivers the payloads sent by the remote page.
func (s *loginReportServer) Reports() <-chan loginbridge.Report {
	return s.reports
}

// Close stops the listener and the HTTP server.
func (s *loginReportServer) Close() error {
	return s.server.Close()
}

func loginReportHandler(token string, reports chan<- loginbridge.Report) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/report", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") != token {
			http.Error(w, "invalid token", http.StatusForbidden)
			return
		}
		report, err := loginbridge.DecodeReport(r.URL.Query().Get("d"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		select {
		case reports <- report:
		default:
			// The window already received a report; do not block the server.
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="pt-BR"><meta charset="utf-8">` +
			`<title>Playnux</title><body style="font-family:system-ui;background:#0b0d12;color:#e8eaf0;` +
			`display:grid;place-items:center;height:100vh;margin:0"><p>Login complete. ` +
			`You can close this window now.</p></body></html>`))
	})
	return mux
}

func randomToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("gerar token de login: %w", err)
	}
	return hex.EncodeToString(buf), nil
}
