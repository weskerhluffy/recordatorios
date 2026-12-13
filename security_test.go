package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// apiRequest arma una petición como la de la UI: Host loopback y
// Content-Type JSON en escrituras.
func apiRequest(method, path, body string) *http.Request {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	r.Host = "127.0.0.1:8765"
	return r
}

const validTask = `{"title":"Pagar la renta","category":"Dinero","due":"2026-12-14T09:00:00Z","recurrence":"mes"}`

// H1: DNS rebinding — un dominio atacante que resuelva a loopback
// llega con su nombre en Host y debe morir en lectura y escritura.
func TestGuardHostRebinding(t *testing.T) {
	s := &server{store: NewStore(nil)}
	h := s.routes()
	for _, method := range []string{"GET", "POST"} {
		body := ""
		if method == "POST" {
			body = validTask
		}
		req := apiRequest(method, "/api/tasks", body)
		req.Host = "evil.example"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s con Host evil.example = %d, quiero 403", method, rec.Code)
		}
	}
	if got := len(s.store.List()); got != 0 {
		t.Errorf("el POST rebinding creó %d tareas, quiero 0", got)
	}
}

// H1: CSRF — Origin cruzado muere aunque el JSON sea válido, y un
// formulario cross-site (text/plain, sin preflight) muere por
// Content-Type. El mismo origen y curl sin Origin pasan.
func TestGuardOriginYContentType(t *testing.T) {
	s := &server{store: NewStore(nil)}
	h := s.routes()

	req := apiRequest("POST", "/api/tasks", validTask)
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("POST con Origin cruzado = %d, quiero 403", rec.Code)
	}

	req = apiRequest("POST", "/api/tasks", validTask)
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden && rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("POST text/plain cross-site = %d, quiero 403 o 415", rec.Code)
	}

	// Sin Origin pero text/plain: también fuera (415).
	req = apiRequest("POST", "/api/tasks", validTask)
	req.Header.Set("Content-Type", "text/plain")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("POST text/plain = %d, quiero 415", rec.Code)
	}
	if got := len(s.store.List()); got != 0 {
		t.Fatalf("se crearon %d tareas por la puerta de atrás, quiero 0", got)
	}

	// Mismo origen, como la UI: pasa. Con charset también.
	req = apiRequest("POST", "/api/tasks", validTask)
	req.Header.Set("Origin", "http://127.0.0.1:8765")
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Errorf("POST mismo origen = %d: %s, quiero 201", rec.Code, rec.Body)
	}

	// DELETE con Origin cruzado también muere.
	id := s.store.List()[0].ID
	req = apiRequest("DELETE", "/api/tasks/"+id, "")
	req.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("DELETE con Origin cruzado = %d, quiero 403", rec.Code)
	}
	if got := len(s.store.List()); got != 1 {
		t.Errorf("el DELETE cruzado borró: quedan %d, quiero 1", got)
	}
}

// Hosts legítimos: loopback en sus formas, IP literal (Tailscale/LAN)
// y el host explícito de -allow-hosts.
func TestHostAllowed(t *testing.T) {
	s := &server{allowHosts: map[string]bool{"laptop.tailnet.ts.net": true}}
	for _, host := range []string{
		"127.0.0.1:8765", "localhost:8765", "[::1]:8765",
		"100.64.1.2:8765", "192.168.1.50:8765",
		"laptop.tailnet.ts.net:8765",
	} {
		if !s.hostAllowed(host) {
			t.Errorf("hostAllowed(%q) = false, quiero true", host)
		}
	}
	for _, host := range []string{"evil.example", "evil.example:8765", "recordatorios.local"} {
		if s.hostAllowed(host) {
			t.Errorf("hostAllowed(%q) = true, quiero false", host)
		}
	}
}

// M6: detectar bind no-loopback para avisar.
func TestIsLoopbackAddr(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8765", "localhost:8765", "[::1]:8765"} {
		if !isLoopbackAddr(addr) {
			t.Errorf("isLoopbackAddr(%q) = false, quiero true", addr)
		}
	}
	for _, addr := range []string{"0.0.0.0:8765", ":8765", "[::]:8765", "192.168.1.50:8765", "100.64.1.2:8765"} {
		if isLoopbackAddr(addr) {
			t.Errorf("isLoopbackAddr(%q) = true, quiero false", addr)
		}
	}
}

// B1: basura tras el JSON se rechaza.
func TestJSONConBasura(t *testing.T) {
	s := &server{store: NewStore(nil)}
	h := s.routes()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, apiRequest("POST", "/api/tasks", validTask+` {"extra":true}`))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("JSON con basura = %d, quiero 400", rec.Code)
	}
}

// B2: recordatorios duplicados se rechazan.
func TestRecordatoriosDuplicados(t *testing.T) {
	dup := []Reminder{{Minutes: 60, On: true}, {Minutes: 60, On: false}}
	if err := ValidateReminders(dup); err == nil {
		t.Error("recordatorios duplicados deberían fallar")
	}
	s := &server{store: NewStore(nil)}
	h := s.routes()
	body := `{"title":"x","due":"2026-12-14T09:00:00Z","reminders":[` +
		`{"minutes":60,"on":true},{"minutes":60,"on":true}]}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, apiRequest("POST", "/api/tasks", body))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST con duplicados = %d, quiero 400", rec.Code)
	}
}

// M1: editar una tarea hecha no la desmarca, ni por API ni en Store.
func TestEditarNoDesmarca(t *testing.T) {
	due := time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	s := NewStore([]Task{{Title: "plantas", Due: due, Done: true}})
	id := s.List()[0].ID
	got, err := s.Update(id, Task{Title: "plantas (editada)", Due: due, Done: false})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Done {
		t.Error("editar una hecha la desmarcó")
	}
	if got.Title != "plantas (editada)" {
		t.Errorf("la edición no se aplicó: %q", got.Title)
	}
}
