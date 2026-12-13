package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDefaultReminders(t *testing.T) {
	got := DefaultReminders()
	want := []int{7 * 24 * 60, 24 * 60, 60}
	if len(got) != len(want) {
		t.Fatalf("defaults: %d recordatorios, quiero %d", len(got), len(want))
	}
	for i, m := range want {
		if got[i].Minutes != m || !got[i].On {
			t.Errorf("default[%d] = %+v, quiero %d min encendido", i, got[i], m)
		}
	}
}

func TestValidateReminders(t *testing.T) {
	six := make([]Reminder, 6)
	if err := ValidateReminders(six); err == nil {
		t.Error("6 recordatorios debería fallar (tope Google: 5)")
	}
	if err := ValidateReminders([]Reminder{{Minutes: maxReminderMin + 1, On: true}}); err == nil {
		t.Error("más de 4 semanas antes debería fallar")
	}
	if err := ValidateReminders([]Reminder{{Minutes: -1, On: true}}); err == nil {
		t.Error("minutos negativos debería fallar")
	}
	if err := ValidateReminders(DefaultReminders()); err != nil {
		t.Errorf("los defaults deben ser válidos: %v", err)
	}
}

func TestGroupPending(t *testing.T) {
	loc := time.FixedZone("test", -8*3600)
	now := time.Date(2026, 12, 12, 18, 0, 0, 0, loc) // sábado
	at := func(days, hour int) time.Time {
		d := startOfDay(now).AddDate(0, 0, days)
		return time.Date(d.Year(), d.Month(), d.Day(), hour, 0, 0, 0, loc)
	}
	tasks := []Task{
		{Title: "ayer", Due: at(-1, 9)},
		{Title: "hoy temprano (ya pasó la hora)", Due: at(0, 7)},
		{Title: "hoy noche", Due: at(0, 20)},
		{Title: "mañana", Due: at(1, 10)},
		{Title: "en 7 días", Due: at(7, 10)},
		{Title: "en 8 días", Due: at(8, 10)},
		{Title: "hecha ayer", Due: at(-1, 9), Done: true},
	}
	g := GroupPending(tasks, now)
	check := func(bucket string, want int) {
		t.Helper()
		if len(g[bucket]) != want {
			t.Errorf("%s: %d tareas, quiero %d (%v)", bucket, len(g[bucket]), want, g[bucket])
		}
	}
	check("Atrasado", 1) // la hecha no cuenta
	check("Hoy", 2)      // por día calendario, no por hora
	check("Mañana", 1)
	check("Esta semana", 1) // +7 incluido
	check("Después", 1)     // +8 ya es después
}

func TestNextOccurrence(t *testing.T) {
	base := time.Date(2026, 1, 31, 9, 0, 0, 0, time.UTC)
	cases := map[string]time.Time{
		"dia":    time.Date(2026, 2, 1, 9, 0, 0, 0, time.UTC),
		"semana": time.Date(2026, 2, 7, 9, 0, 0, 0, time.UTC),
		"anio":   time.Date(2027, 1, 31, 9, 0, 0, 0, time.UTC),
		"":       base,
	}
	for rec, want := range cases {
		if got := NextOccurrence(base, rec); !got.Equal(want) {
			t.Errorf("NextOccurrence(%q) = %v, quiero %v", rec, got, want)
		}
	}
	// "mes" desde 31-ene: AddDate normaliza a principios de marzo.
	// Documentado, no ideal; la recurrencia real la resuelve To Do.
	if got := NextOccurrence(base, "mes"); got.Month() != time.March {
		t.Errorf("NextOccurrence(mes) = %v, esperaba normalización de AddDate", got)
	}
}

func TestCompleteRecurrentRenace(t *testing.T) {
	due := time.Date(2026, 12, 12, 18, 0, 0, 0, time.UTC)
	s := NewStore([]Task{{Title: "fruta", Due: due, Recurrence: "semana"}})
	id := s.List()[0].ID
	got, err := s.Complete(id, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Done {
		t.Error("una recurrente completada renace pendiente, no queda hecha")
	}
	if want := due.AddDate(0, 0, 7); !got.Due.Equal(want) {
		t.Errorf("nueva fecha = %v, quiero %v", got.Due, want)
	}
}

func TestAPI(t *testing.T) {
	s := &server{store: NewStore(nil)}
	h := s.routes()

	// Crear sin recordatorios: entran los defaults.
	body := `{"title":"Pagar la renta","category":"Dinero","due":"2026-12-14T09:00:00Z","recurrence":"mes"}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, apiRequest("POST", "/api/tasks", body))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/tasks = %d: %s", rec.Code, rec.Body)
	}
	var created Task
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if len(created.Reminders) != 3 || created.SharedID == "" {
		t.Errorf("creada sin defaults o sin sharedId: %+v", created)
	}

	// Listar.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, apiRequest("GET", "/api/tasks", ""))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Pagar la renta") {
		t.Fatalf("GET /api/tasks = %d: %s", rec.Code, rec.Body)
	}

	// Más de 5 recordatorios: 400.
	bad := `{"title":"x","due":"2026-12-14T09:00:00Z","reminders":[` +
		`{"minutes":1,"on":true},{"minutes":2,"on":true},{"minutes":3,"on":true},` +
		`{"minutes":4,"on":true},{"minutes":5,"on":true},{"minutes":6,"on":true}]}`
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, apiRequest("POST", "/api/tasks", bad))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("6 recordatorios = %d, quiero 400", rec.Code)
	}

	// Borrar y 404 al repetir.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, apiRequest("DELETE", "/api/tasks/"+created.ID, ""))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, apiRequest("DELETE", "/api/tasks/"+created.ID, ""))
	if rec.Code != http.StatusNotFound {
		t.Errorf("DELETE repetido = %d, quiero 404", rec.Code)
	}
}
