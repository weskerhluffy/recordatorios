package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Reminder es un aviso previo al vencimiento. Minutes=0 significa
// "al momento". Google Calendar admite máximo 5 por evento y hasta
// 4 semanas (40320 minutos) antes; esas cotas se validan aquí para
// que el esqueleto ya hable el mismo idioma que la API real.
type Reminder struct {
	Minutes int  `json:"minutes"`
	On      bool `json:"on"`
}

// Task es el modelo único de la interfaz. En fases siguientes cada
// campo tendrá su sistema dueño (ver docs/arquitectura.md): título,
// categoría, recurrencia y hecho viven en Microsoft To Do; la hora y
// los recordatorios viven en Google Calendar. SharedID es el UUID
// invisible que ligará la tarea con su evento espejo.
type Task struct {
	ID         string     `json:"id"`
	SharedID   string     `json:"sharedId"`
	Title      string     `json:"title"`
	Category   string     `json:"category"`
	Due        time.Time  `json:"due"`
	Recurrence string     `json:"recurrence"` // "", "dia", "semana", "mes", "anio"
	Reminders  []Reminder `json:"reminders"`
	Done       bool       `json:"done"`
}

const (
	maxReminders   = 5
	maxReminderMin = 4 * 7 * 24 * 60 // 4 semanas, tope de Google Calendar
)

// DefaultReminders son los defaults sensibles del alta: 1 semana,
// 1 día y 1 hora antes, todos encendidos y ajustables.
func DefaultReminders() []Reminder {
	return []Reminder{
		{Minutes: 7 * 24 * 60, On: true},
		{Minutes: 24 * 60, On: true},
		{Minutes: 60, On: true},
	}
}

func ValidateReminders(rs []Reminder) error {
	if len(rs) > maxReminders {
		return fmt.Errorf("máximo %d recordatorios por tarea", maxReminders)
	}
	seen := map[int]bool{}
	for _, r := range rs {
		if r.Minutes < 0 || r.Minutes > maxReminderMin {
			return errors.New("recordatorio fuera de rango (0 a 4 semanas antes)")
		}
		if seen[r.Minutes] {
			return errors.New("recordatorios duplicados")
		}
		seen[r.Minutes] = true
	}
	return nil
}

func validRecurrence(r string) bool {
	switch r {
	case "", "dia", "semana", "mes", "anio":
		return true
	}
	return false
}

// NextOccurrence avanza una fecha según la regla de recurrencia.
// En producción esto lo hace To Do al completar; aquí sirve para que
// el esqueleto ya se comporte como manda la spec.
func NextOccurrence(due time.Time, recurrence string) time.Time {
	switch recurrence {
	case "dia":
		return due.AddDate(0, 0, 1)
	case "semana":
		return due.AddDate(0, 0, 7)
	case "mes":
		return due.AddDate(0, 1, 0)
	case "anio":
		return due.AddDate(1, 0, 0)
	}
	return due
}

// Bucket names, en el orden en que se pintan en la franjita.
var BucketOrder = []string{"Atrasado", "Hoy", "Mañana", "Esta semana", "Después"}

// GroupPending agrupa las tareas pendientes para la franjita derecha.
// La comparación es por día calendario en la zona de `now`, no por
// horas: una tarea de hoy a las 07:00 vista a las 18:00 sigue en
// "Hoy", no cae a "Atrasado" hasta mañana.
func GroupPending(tasks []Task, now time.Time) map[string][]Task {
	groups := map[string][]Task{}
	for _, name := range BucketOrder {
		groups[name] = []Task{}
	}
	today := startOfDay(now)
	for _, t := range tasks {
		if t.Done {
			continue
		}
		d := startOfDay(t.Due.In(now.Location()))
		switch {
		case d.Before(today):
			groups["Atrasado"] = append(groups["Atrasado"], t)
		case d.Equal(today):
			groups["Hoy"] = append(groups["Hoy"], t)
		case d.Equal(today.AddDate(0, 0, 1)):
			groups["Mañana"] = append(groups["Mañana"], t)
		case !d.After(today.AddDate(0, 0, 7)):
			groups["Esta semana"] = append(groups["Esta semana"], t)
		default:
			groups["Después"] = append(groups["Después"], t)
		}
	}
	for _, name := range BucketOrder {
		sort.Slice(groups[name], func(i, j int) bool {
			return groups[name][i].Due.Before(groups[name][j].Due)
		})
	}
	return groups
}

func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// Store es el almacén en memoria del esqueleto. La interfaz (List,
// Create, Update, Delete, Complete) es el punto donde en fases
// siguientes entrarán los clientes de Microsoft Graph y Google
// Calendar sin tocar los handlers HTTP.
type Store struct {
	mu    sync.Mutex
	tasks map[string]*Task
	order []string
}

func NewStore(seed []Task) *Store {
	s := &Store{tasks: map[string]*Task{}}
	for _, t := range seed {
		t := t
		if t.ID == "" {
			t.ID = newID()
		}
		if t.SharedID == "" {
			t.SharedID = newID()
		}
		s.tasks[t.ID] = &t
		s.order = append(s.order, t.ID)
	}
	return s
}

func (s *Store) List() []Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Task, 0, len(s.order))
	for _, id := range s.order {
		if t, ok := s.tasks[id]; ok {
			out = append(out, *t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Due.Before(out[j].Due) })
	return out
}

func normalize(t *Task) error {
	t.Title = strings.TrimSpace(t.Title)
	if t.Title == "" {
		return errors.New("el título no puede ir vacío")
	}
	if t.Category == "" {
		t.Category = "Casa"
	}
	if t.Due.IsZero() {
		return errors.New("falta la fecha y hora")
	}
	if !validRecurrence(t.Recurrence) {
		return errors.New("recurrencia no válida")
	}
	if t.Reminders == nil {
		t.Reminders = DefaultReminders()
	}
	return ValidateReminders(t.Reminders)
}

func (s *Store) Create(t Task) (Task, error) {
	if err := normalize(&t); err != nil {
		return Task{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t.ID = newID()
	t.SharedID = newID()
	stored := t
	s.tasks[t.ID] = &stored
	s.order = append(s.order, t.ID)
	return stored, nil
}

func (s *Store) Update(id string, t Task) (Task, error) {
	if err := normalize(&t); err != nil {
		return Task{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.tasks[id]
	if !ok {
		return Task{}, errNotFound
	}
	t.ID = id
	t.SharedID = old.SharedID // el vínculo nunca cambia al editar
	t.Done = old.Done         // editar no desmarca; para eso está Complete
	stored := t
	s.tasks[id] = &stored
	return stored, nil
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tasks[id]; !ok {
		return errNotFound
	}
	delete(s.tasks, id)
	return nil
}

// Complete marca hecho/no hecho. Si se completa una recurrente, la
// tarea renace en su siguiente ocurrencia y sigue pendiente, igual
// que hará To Do en producción (spec: "Recurrencia se completa y
// renace").
func (s *Store) Complete(id string, done bool) (Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[id]
	if !ok {
		return Task{}, errNotFound
	}
	if done && t.Recurrence != "" && !t.Done {
		t.Due = NextOccurrence(t.Due, t.Recurrence)
		t.Done = false
	} else {
		t.Done = done
	}
	return *t, nil
}

var errNotFound = errors.New("tarea no encontrada")

// seedTasks genera datos falsos relativos a hoy para que el demo
// siempre se vea vivo: algo atrasado, algo hoy, y resto de la semana.
func seedTasks(now time.Time) []Task {
	at := func(days, hour, min int) time.Time {
		d := startOfDay(now).AddDate(0, 0, days)
		return time.Date(d.Year(), d.Month(), d.Day(), hour, min, 0, 0, now.Location())
	}
	r := func(mins ...int) []Reminder {
		out := []Reminder{}
		for _, m := range mins {
			out = append(out, Reminder{Minutes: m, On: true})
		}
		return out
	}
	return []Task{
		{Title: "Pagar la tarjeta", Category: "Dinero", Due: at(-1, 9, 0), Recurrence: "mes", Reminders: r(10080, 1440)},
		{Title: "Comprar fruta", Category: "Casa", Due: at(0, 18, 0), Recurrence: "semana", Reminders: r(60)},
		{Title: "Llamar al dentista", Category: "Salud", Due: at(1, 10, 0), Reminders: r(1440, 60)},
		{Title: "Entregar el reporte", Category: "Trabajo", Due: at(2, 12, 0), Reminders: r(1440)},
		{Title: "Revisar estado de cuenta", Category: "Dinero", Due: at(2, 19, 0), Recurrence: "mes", Reminders: r(1440)},
		{Title: "Basura reciclable", Category: "Casa", Due: at(3, 7, 0), Recurrence: "semana", Reminders: r(0)},
		{Title: "Renovar la licencia", Category: "Trámites", Due: at(4, 9, 0), Recurrence: "anio", Reminders: r(10080, 1440)},
		{Title: "Cena con amigos", Category: "Casa", Due: at(4, 20, 0), Reminders: r(1440)},
		{Title: "Regar las plantas", Category: "Casa", Due: at(5, 8, 0), Recurrence: "semana", Reminders: r(60), Done: true},
		{Title: "Pagar la renta", Category: "Dinero", Due: at(9, 9, 0), Recurrence: "mes", Reminders: r(10080, 1440)},
		{Title: "Respaldar la compu", Category: "Trabajo", Due: at(14, 16, 0), Recurrence: "mes", Reminders: r(1440)},
	}
}
