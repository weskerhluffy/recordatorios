// recordatorios: servidor local de una sola interfaz sobre
// Microsoft To Do + Google Calendar.
//
// Esqueleto (bead-07): datos falsos en memoria y API JSON mínima.
// Los clientes reales de Graph/Calendar entran después detrás de
// Store, sin tocar los handlers.
package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

//go:embed web/index.html
var indexHTML []byte

type server struct {
	store *Store
	// allowHosts son nombres de host extra aceptados en la cabecera
	// Host (p. ej. el nombre MagicDNS de Tailscale). Loopback y las
	// IP literales siempre pasan; ver guard.
	allowHosts map[string]bool
}

func main() {
	addr := flag.String("addr", envOr("RECORDATORIOS_ADDR", "127.0.0.1:8765"),
		"dirección de escucha (solo localhost por defecto)")
	allowHosts := flag.String("allow-hosts", envOr("RECORDATORIOS_ALLOW_HOSTS", ""),
		"hosts extra aceptados, separados por coma (p. ej. nombre de Tailscale)")
	flag.Parse()

	s := &server{
		store:      NewStore(seedTasks(time.Now())),
		allowHosts: parseAllowHosts(*addr, *allowHosts),
	}
	if !isLoopbackAddr(*addr) {
		log.Printf("⚠ AVISO: %s no es loopback; la API queda expuesta a la red "+
			"sin autenticación. Úsalo solo tras Tailscale o similar.", *addr)
	}
	srv := &http.Server{
		Addr:              *addr,
		Handler:           s.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	log.Printf("recordatorios en http://%s  (Ctrl-C para parar)", *addr)
	log.Fatal(srv.ListenAndServe())
}

// parseAllowHosts reúne los hosts aceptados además de loopback/IP
// literales: el host concreto de -addr si no es comodín, más los de
// -allow-hosts.
func parseAllowHosts(addr, extra string) map[string]bool {
	out := map[string]bool{}
	if host, _, err := net.SplitHostPort(addr); err == nil && host != "" &&
		host != "0.0.0.0" && host != "::" {
		out[strings.ToLower(host)] = true
	}
	for _, h := range strings.Split(extra, ",") {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			out[h] = true
		}
	}
	return out
}

// isLoopbackAddr dice si la dirección de escucha es solo local.
// Sin host (":8765") o comodín (0.0.0.0/::) escucha en todas las
// interfaces: no es loopback.
func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexHTML)
	})
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /api/tasks", s.listTasks)
	mux.HandleFunc("POST /api/tasks", s.createTask)
	mux.HandleFunc("PUT /api/tasks/{id}", s.updateTask)
	mux.HandleFunc("DELETE /api/tasks/{id}", s.deleteTask)
	mux.HandleFunc("POST /api/tasks/{id}/complete", s.completeTask)
	return s.guard(mux)
}

// guard es la defensa local contra CSRF y DNS rebinding (H1 de la
// revisión bead-07). Este servidor guardará tokens OAuth: ninguna
// página abierta en el navegador debe poder leer ni escribir aquí.
//
//   - Host: solo loopback, IP literales (una IP no puede ser rebinding)
//     o hosts explícitos de -allow-hosts. Un dominio atacante que
//     resuelva a 127.0.0.1 llega con su propio nombre en Host y muere.
//   - Origin: si viene, debe ser el mismo origen (host idéntico al de
//     la petición). Los navegadores lo mandan en todo POST/PUT/DELETE
//     y en fetch; curl y clientes no-navegador no lo mandan y pasan,
//     pero esos no son el vector CSRF.
//   - Escrituras con cuerpo (POST/PUT): Content-Type application/json
//     obligatorio. Un formulario cross-site solo puede mandar
//     text/plain/urlencoded/multipart sin preflight; exigir JSON lo
//     bloquea, y un fetch cross-site con JSON exige preflight CORS
//     que este servidor nunca concede.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self' 'unsafe-inline'; "+
				"style-src 'self' 'unsafe-inline'; img-src 'self' data:; "+
				"frame-ancestors 'none'; base-uri 'none'; form-action 'self'")

		if !s.hostAllowed(r.Host) {
			writeError(w, http.StatusForbidden,
				fmt.Errorf("host no permitido: %s", r.Host))
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") ||
				!strings.EqualFold(u.Host, r.Host) {
				writeError(w, http.StatusForbidden,
					errors.New("origen cruzado no permitido"))
				return
			}
		}
		if r.Method == http.MethodPost || r.Method == http.MethodPut {
			mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mt != "application/json" {
				writeError(w, http.StatusUnsupportedMediaType,
					errors.New("se exige Content-Type: application/json"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) hostAllowed(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "localhost" || s.allowHosts[host] {
		return true
	}
	// IP literal (loopback, LAN o Tailscale): el navegador conectó a
	// esa IP directamente; no hay nombre que rebindar.
	return net.ParseIP(host) != nil
}

func (s *server) listTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.List())
}

func (s *server) createTask(w http.ResponseWriter, r *http.Request) {
	var t Task
	if err := decodeJSON(r, &t); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	created, err := s.store.Create(t)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *server) updateTask(w http.ResponseWriter, r *http.Request) {
	var t Task
	if err := decodeJSON(r, &t); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	updated, err := s.store.Update(r.PathValue("id"), t)
	if errors.Is(err, errNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *server) deleteTask(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Delete(r.PathValue("id")); errors.Is(err, errNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) completeTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Done bool `json:"done"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	t, err := s.store.Complete(r.PathValue("id"), body.Done)
	if errors.Is(err, errNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	// Nada de basura tras el objeto (B1): un segundo Decode debe
	// encontrarse el EOF limpio.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("datos extra tras el JSON")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
