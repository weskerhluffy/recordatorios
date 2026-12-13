# recordatorios

Una sola interfaz sencilla sobre dos sistemas que ya funcionan:

- **Microsoft To Do** guarda la tarea: categoría, recurrencia, hecho/no hecho.
- **Google Calendar** guarda el evento y sus múltiples recordatorios.

La interfaz (minimalista, estilo Fluxbox de hace 20 años) es lo único nuevo:

- Calendario semanal **ancho**, tipo Google Calendar, con los pendientes
  visibles dentro de cada día a su hora.
- **Franja a la derecha** con la lista scrollable tipo To Do:
  Atrasado / Hoy / Mañana / Esta semana / Después, circulito de hecho,
  alta rápida con Enter.
- Alta en **una sola pantalla tipo alarma**: qué, cuándo (chips
  Hoy/Mañana/En 1 semana + fecha), hora (chips + hora), recurrencia de un
  toque (cada día/semana/mes/año) y recordatorios con defaults sensibles
  (1 semana / 1 día / 1 hora antes), cada uno ajustable o apagable.
- Buscador de tareas y filtro por categoría. Clic en un día = nueva tarea
  ese día. Teclas: `n` nueva, `/` buscar, `Del` borrar.

Mock aprobado por el dueño el 2026-12-12 («así está al mero tiro»).

## Cómo se construye (mini Gas Town)

Receta acordada en octubre de 2026:

1. Los requerimientos son **escenarios BDD congelados** en `spec/`.
   Nadie los modifica para pasarlos; solo cambian con OK del dueño.
2. Agentes (polecats) trabajan en paralelo, cada uno en su rama.
3. **Revisión cruzada**: quien revisa un PR no es quien lo escribió.
4. **Nunca auto-merge.** El Mayor (WQ3) fusiona tras revisión y CI verde.
5. Sin repo + CI, la revisión es teatro. Por eso esto vive en GitHub.

## Estado

Fase 0: spec BDD + investigación de APIs (Microsoft Graph / To Do,
Google Calendar) + arquitectura. Ver `beads.md`.

## Esqueleto (bead-07)

Servidor local en Go (solo librería estándar) con la interfaz del
mock y datos falsos en memoria:

```sh
go run .        # http://127.0.0.1:8765
go test ./...
```

Detalle, API JSON y qué falta: `docs/esqueleto.md`.
