# Revisión cruzada bead-07 (esqueleto)

Revisor: agente distinto al constructor. Alcance: `main.go`, `tasks.go`,
`tasks_test.go`, `web/index.html`, contra `spec/recordatorios.feature`
(congelada, no tocada) y `AGENTS.md`. No se editó código.

Verificación ejecutada: `go vet ./...` limpio; `go test ./... -count=1`
verde (6 pruebas). Además se levantó el binario y se probó la API en
vivo con curl (resultados citados abajo).

## Veredicto: APROBADO CON ARREGLOS

El esqueleto cumple el mock y la parte de la spec que le toca a esta
fase. No debe conectarse a tokens reales de Microsoft/Google hasta
cerrar los hallazgos altos de seguridad local (H1) y conviene cerrar
los medios de interfaz antes de la Fase 1.

## Spec: qué cumple y qué no (por diseño de la fase)

| Escenario | Estado |
|---|---|
| Alta en una sola pantalla | Parcial: alta local con recurrencia y `sharedId`; To Do/Calendar llegan en bead-08+ |
| Recordatorios defaults sensibles | Cumple: 1 sem/1 día/1 h, ajustar/apagar/quitar/añadir, tope 5 |
| Semana ancha | Cumple: 7 columnas, rejilla, color por categoría, navegación + Hoy |
| Franjita a la derecha | Cumple: siempre a la derecha (el calendario hace scroll interno), grupos correctos, atrasado visible |
| Marcar hecho desde cualquier lado | Cumple en local; historial solo en memoria |
| Alta rápida con Enter | Cumple: hoy 18:00, aviso 1 h |
| Clic en un día crea ahí | Cumple |
| Buscar y filtrar | Cumple en calendario y franjita |
| Editar y borrar sin duplicar | Parcial: local sí, `sharedId` estable al editar; sincronización aún no existe |
| Recurrencia se completa y renace | Parcial: renace en local (ver M3) |

## Hallazgos

### Alto

- **H1. CSRF y DNS rebinding contra el servidor local.** Sin auth, sin
  validar `Origin`/`Host` y sin exigir `Content-Type: application/json`
  en `decodeJSON` (`main.go`). Probado en vivo: un POST con
  `Content-Type: text/plain` y `Origin: https://evil.example` creó una
  tarea (201), y un GET con `Host: evil.example` respondió 200. Hoy
  solo hay datos falsos, pero este servidor guardará tokens OAuth:
  cualquier página abierta en el navegador podría crear/borrar tareas
  (y mañana, disparar escrituras a To Do/Calendar). Arreglo: exigir
  JSON, validar Host loopback y Origin mismo-origen (o token CSRF),
  antes de bead-08.

### Medio

- **M1. Editar una tarea hecha la desmarca.** `saveTask()` manda
  siempre `done:false` en el payload (`web/index.html`), así que
  editar título/hora de una completada la revive en pendientes.
  Debe preservar el `done` actual al editar.
- **M2. El alta hereda estado de la edición anterior.** `toggleAdd()` y
  `addOnDay()` resetean título y recordatorios, pero no fecha, hora,
  categoría ni recurrencia: tras editar una tarea, "+ Añadir" abre con
  los valores viejos. Riesgo de crear tareas en fecha equivocada.
- **M3. Completar recurrente no deja historial y renace atrasada.**
  `Store.Complete` muta la misma tarea: la ocurrencia completada no
  queda registrada (la spec pide que lo hecho no se borre del
  historial) y si estaba vencida por varios periodos, avanza uno solo
  y sigue en Atrasado. En producción To Do decide, pero el esqueleto
  debe al menos avanzar hasta la próxima fecha futura o documentar
  que completar N veces es el comportamiento esperado.
- **M4. Fecha/hora inválida rompe el guardado en silencio.** Si el
  campo fecha u hora queda vacío, `new Date(...)` es inválido y
  `toISOString()` lanza sin capturar: no se guarda y no se muestra
  error. Validar antes y mostrar el error en la barra de estado.
- **M5. Tareas a la misma hora se tapan.** En la columna del día cada
  evento se posiciona absoluto por hora sin carriles: dos tareas a las
  09:00 quedan una sobre otra y una es invisible e inclickeable
  (la spec: "cada tarea aparece dentro de su día"). El mock tenía el
  mismo defecto; en el producto hay que repartir ancho o apilar.
- **M6. `-addr` puede abrir el puerto a la LAN sin aviso.** El default
  loopback es correcto, pero `RECORDATORIOS_ADDR=0.0.0.0:8765` expone
  una API sin auth a toda la red sin ninguna advertencia. Avisar en el
  log o negarse a bind no-loopback sin flag explícito.

### Bajo

- **B1.** JSON con basura tras el objeto se acepta (201 probado):
  falta verificar EOF tras el primer `Decode`.
- **B2.** Recordatorios duplicados se aceptan (201 probado); Google
  puede rechazar overrides duplicados. Deduplicar o validar.
- **B3.** `GroupPending` en Go no lo usa nadie (la UI agrupa en JS):
  dos implementaciones de la misma regla que pueden divergir. O la
  API expone los grupos, o se borra el código muerto y la prueba pasa
  a cubrir la lógica JS.
- **B4.** Recurrencia mensual desde día 31 cae a marzo (normalización
  `AddDate`, documentada y probada) y anual desde 29-feb cae a 1-mar.
  Aceptable en esqueleto; la real la calcula To Do.
- **B5.** `sharedId` es hex de 128 bits, no UUID con guiones como dice
  la doc. Funciona igual para `extendedProperties`, pero que la doc y
  el código digan lo mismo.
- **B6.** Sin timeouts en el servidor HTTP ni cabeceras de seguridad
  (CSP, `X-Content-Type-Options`). Riesgo bajo en localhost; barato
  de añadir junto con H1.
- **B7.** Título y categoría sin tope de longitud (solo el body de
  1 MB) y categoría arbitraria vía API que la UI pinta gris. Inocuo
  hoy; validar cuando entren las categorías reales de To Do.
- **B8.** `Store.order` nunca se poda al borrar y `List()` comparte el
  slice de recordatorios con el almacén. Sin efecto práctico a esta
  escala.

## Lo que está bien

- Solo librería estándar, un binario con UI embebida, bind loopback
  por defecto: fiel a `AGENTS.md` y a la arquitectura aprobada.
- Agrupación por día calendario (no por hora) correcta en Go y JS,
  con prueba que lo fija; "Esta semana" incluye +7 y excluye +8.
- Validación de recordatorios alineada con los límites reales de
  Google (máx. 5, máx. 4 semanas) en servidor y UI.
- Escape HTML consistente en títulos/categorías/búsqueda; sin XSS
  evidente. IDs generados en servidor, `sharedId` inmutable al editar.
- Zona horaria: la UI manda ISO con offset del navegador y agrupa en
  hora local; el servidor siembra en hora local. Sin desfases
  detectados en el flujo normal.
