# Esqueleto (bead-07, polecat D)

Servidor local en Go, **solo librería estándar**, un binario con la
interfaz embebida (`go:embed`). Datos falsos en memoria; la API JSON
es el punto donde después entran Microsoft Graph y Google Calendar.

## Cómo correrlo

Requiere Go ≥ 1.23 (en Slackware: paquete `go` de SlackBuilds o el
tarball oficial en `/usr/local/go`).

```sh
cd recordatorios
go run .                 # http://127.0.0.1:8765
go build -o recordatorios . && ./recordatorios
./recordatorios -addr 127.0.0.1:9000     # otro puerto
RECORDATORIOS_ADDR=127.0.0.1:9000 ./recordatorios
```

Solo escucha en localhost por defecto. Para el teléfono, el plan es
`tailscale serve` delante (ver `docs/arquitectura.md`), no abrir el
puerto a la LAN.

## Pruebas

```sh
go vet ./...
go test ./...
```

Cubren: defaults de recordatorios (1 semana/1 día/1 hora), tope de
5 recordatorios y rango de 4 semanas (límites reales de Google
Calendar), agrupación de la franjita (Atrasado/Hoy/Mañana/Esta
semana/Después, por día calendario), siguiente ocurrencia por
recurrencia, renacimiento de recurrentes al completar, y CRUD de la
API con `httptest`.

## API JSON

| Método | Ruta | Qué hace |
|---|---|---|
| GET | `/api/health` | `{"ok":true}` |
| GET | `/api/tasks` | lista ordenada por vencimiento |
| POST | `/api/tasks` | crea; sin `reminders` entran los defaults |
| PUT | `/api/tasks/{id}` | edita (el `sharedId` no cambia) |
| DELETE | `/api/tasks/{id}` | borra |
| POST | `/api/tasks/{id}/complete` | `{"done":true}`; si es recurrente, renace en la siguiente fecha |

Modelo de tarea: `id`, `sharedId` (UUID invisible que ligará To Do
con Calendar), `title`, `category`, `due` (RFC 3339),
`recurrence` (`""`, `dia`, `semana`, `mes`, `anio`),
`reminders: [{minutes, on}]` (`minutes: 0` = al momento), `done`.

## Qué hay y qué no

Hay: la interfaz completa del mock aprobado contra esta API —
semana ancha con rejilla de horas, franjita scrollable agrupada con
circulito y alta rápida con Enter (hoy 18:00, aviso 1 hora antes),
alta tipo alarma con chips de fecha/hora, recurrencia de un toque y
recordatorios ajustables (máx. 5), buscador, filtro por categoría,
clic en día, teclas `n` `/` `Del`, navegación de semanas + Hoy,
temas gris/azul/verde (el tema se guarda en `localStorage`).

No hay todavía: persistencia (al reiniciar vuelven los datos
falsos, generados relativos a hoy), auth ni llamadas a Microsoft
Graph / Google Calendar (bead-08 en adelante), PWA/manifest,
posponer +1 día desde la franjita, ni duración de evento. La
recurrencia mensual desde día 31 usa la normalización de
`time.AddDate` (cae a principios del mes siguiente); en producción
la siguiente ocurrencia la calcula To Do, no nosotros.
