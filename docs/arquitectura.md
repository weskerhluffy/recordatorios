# Arquitectura propuesta (bead-06, polecat C)

## Recomendación en una frase

Un **servidor local chiquito en la laptop Slackware** (un solo binario,
sin frameworks) que sirve la interfaz Fluxbox como **PWA** y hace él
mismo las llamadas a Microsoft Graph y Google Calendar. El teléfono
entra por **Tailscale**. Los tokens OAuth viven cifrados en la laptop y
nunca salen de ahí. To Do y Calendar siguen siendo los sistemas de
registro: si la laptop está apagada, las apps oficiales siguen
funcionando y no se pierde nada, solo se pausa nuestra interfaz.

La idea que ordena todo lo demás: **nuestra app no guarda los datos,
guarda el pegamento**. La tarea vive en To Do, el evento y sus avisos
viven en Calendar, y nosotros solo guardamos el vínculo entre ambos y
el estado de sincronización. Eso hace que casi cualquier decisión sea
reversible: si mañana se apaga el proyecto, las tareas y los eventos
siguen existiendo en sus sistemas.

## Dónde corre

### Recomendado: local en la laptop + PWA + Tailscale

- Un proceso en la laptop escucha en `127.0.0.1` y sirve la interfaz.
- En la laptop se usa en el Chrome que ya existe: **una sola pestaña**,
  página sin frameworks, peso total menor a 100 KB. Nada que trabe una
  máquina i5-6200U con 16 GB sin swap.
- En el teléfono se instala como PWA (manifest + service worker que
  cachea solo el cascarón HTML/CSS/JS, nunca datos) y se llega a ella
  por la IP/MagicDNS de Tailscale, con HTTPS vía `tailscale serve`.
  Solo dispositivos de la tailnet pueden siquiera ver el puerto.
- Si la laptop duerme o se apaga, la interfaz no responde en el
  teléfono, pero **los recordatorios siguen llegando** porque los
  dispara Google Calendar, y las tareas se pueden ver/marcar en la app
  de To Do. Al despertar la laptop, el reconciliador pone todo al día.
  La caída degrada la comodidad, no los datos.

### Alternativas descartadas

| Opción | Por qué no |
|---|---|
| Hospedada (VPS / nube) | Los refresh tokens de Microsoft y Google vivirían en máquina ajena, justo lo que se quiere evitar. Además cuesta renta mensual y hay que mantenerla parchada. Su única ventaja (siempre encendida) no compensa, porque los avisos ya los da Calendar. |
| App de escritorio (Electron/Tauri) | Electron es otro Chrome comiendo RAM en una máquina sin swap; Tauri es ligero pero igual deja fuera el teléfono, y habría que mantener dos clientes. |
| App nativa Android + web | Duplica la interfaz y la lógica de sincronización. La PWA cubre el teléfono con el mismo código. |
| Solo frontend en el navegador (SPA sin servidor) | Los tokens quedarían en el navegador (localStorage/IndexedDB), expuestos a cualquier XSS y atados a ese perfil de Chrome. Además CORS y el refresco de tokens se vuelven frágiles. El servidor local existe precisamente para que el navegador nunca vea un token. |
| Servidor en la LAN sin Tailscale | Funciona, pero expone la interfaz a toda la red local y el HTTPS casero es un dolor. Tailscale ya resuelve identidad, cifrado y nombre. Queda como respaldo si Tailscale no se quiere usar, con autenticación propia obligatoria. |

## Stack mínimo

- **Backend: Go con solo la librería estándar** (`net/http`), un
  binario estático único, la interfaz embebida con `go:embed`.
  Consumo esperado: decenas de MB de RAM, arranque instantáneo, cero
  dependencias que se pudran en Slackware, compilación cruzada trivial
  si algún día corre en otra máquina. Sin ORM, sin framework web:
  son ~6 rutas JSON propias y dos clientes HTTP (Graph y Calendar).
- **Frontend: HTML/CSS/JS vanilla**, un solo archivo por pieza, sin
  paso de build. El CSS sale del mock aprobado (biselado Fluxbox,
  temas gris/azul/verde). Nada de React/Vue: la vista es una rejilla
  semanal y una lista; el estado cabe en un objeto y un `render()`,
  como ya demostró el mock.
- **Almacén local: un archivo SQLite** (driver Go puro) o, si se
  quiere cero dependencias, un JSON con escritura atómica
  (temporal + rename). El volumen es ridículo: una fila por tarea
  vinculada. Recomiendo SQLite por las transacciones del
  reconciliador, pero la decisión es reversible porque el contenido
  es reconstruible (ver ID compartido).
- **Sin cola de mensajes, sin Redis, sin Docker.** Un proceso, un
  archivo de datos, un archivo de configuración.

## Tokens OAuth: que no salgan de la máquina

- Flujo **authorization code + PKCE** con redirect loopback
  (`http://127.0.0.1:<puerto>/callback`), que tanto Microsoft
  (cliente público, sin secreto) como Google (cliente tipo desktop)
  soportan. El dueño se firma una vez en su navegador; la app nunca
  ve su contraseña.
- **Scopes mínimos**: Microsoft `Tasks.ReadWrite` + `offline_access`
  (+ `User.Read` solo para mostrar la cuenta); Google
  `https://www.googleapis.com/auth/calendar.events` (eventos, no el
  calendario completo ni Gmail). Nada más.
- Los refresh tokens se guardan **cifrados en disco**
  (`~/.local/share/recordatorios/tokens.enc`, permisos `0600`), con
  la clave en **KWallet** si está disponible en su KDE; si no, clave
  en archivo `0600` separado del cifrado. Nunca en el repo, nunca en
  logs, nunca en el navegador: el frontend solo recibe una cookie de
  sesión `HttpOnly` + `SameSite=Lax` del servidor local.
- El `client_id` de Google y su "secreto" de cliente desktop no son
  realmente secretos, pero igual viven en configuración local
  `0600`, fuera de git.
- Rotación: cada refresco guarda el token nuevo de inmediato
  (Microsoft rota refresh tokens); si un refresco falla por
  revocación, la interfaz muestra "reconecta Microsoft/Google" en vez
  de fallar en silencio.

## Modelo de datos e ID compartido

Cada tarea creada desde nuestra interfaz recibe un **UUID propio** que
se escribe en **ambos** sistemas, invisible para el dueño:

- En Google Calendar: `extendedProperties.private.recordatorios_id`
  del evento (propiedad privada, no se ve en la UI de Calendar y se
  puede buscar por ella).
- En Microsoft To Do: una línea marcador al final del cuerpo de la
  tarea (`recordatorios:id=<uuid>`), porque Graph no ofrece
  propiedades personalizadas arbitrarias en `todoTask`. Es visible si
  el dueño abre el detalle en la app oficial; es el precio de no
  depender solo de la base local. Alternativa a discutir con el
  Mayor: guardar el vínculo solo en local y aceptar que si se pierde
  el archivo de datos hay que re-emparejar a mano.

La base local guarda solo el pegamento:

```text
vinculos(
  uuid, todo_list_id, todo_task_id, calendar_id, event_id,
  hash_todo, hash_cal,        -- foto del último estado sincronizado
  actualizado_en, borrado_en  -- tombstone para no resucitar
)
config(clave, valor)          -- lista y calendario elegidos, colores
sync_estado(clave, valor)     -- cursores/etags de cada API
```

Como el UUID vive en ambos lados, la tabla `vinculos` es una **caché
reconstruible**: si se pierde, se escanean los eventos con
`recordatorios_id` y las tareas con marcador y se rearma sola.

### Reparto de autoridad por campo

| Campo | Manda | Se refleja en |
|---|---|---|
| Título, categoría, hecho/no hecho, recurrencia | To Do | resumen del evento |
| Fecha y hora de vencimiento | To Do (`dueDateTime`) | inicio/fin del evento |
| Recordatorios (cuántos y cuándo) | Calendar (`reminders.overrides`) | — (To Do solo tiene un aviso; se ignora) |
| Color | configuración local por categoría | color del bloque en la interfaz |

Decisiones que simplifican todo:

- **El evento de Calendar NO es recurrente.** Es un evento espejo de
  la *próxima* ocurrencia. Al completar la tarea, To Do genera la
  siguiente fecha y nosotros **movemos el mismo evento** a esa fecha,
  conservando sus recordatorios. Así nunca hay que traducir entre la
  recurrencia de Graph (`patternedRecurrence`) y RRULE de Google, ni
  pelear con excepciones de serie. Cumple el escenario "Recurrencia
  se completa y renace" de la spec.
- **Calendario dedicado** ("Recordatorios") para los eventos espejo,
  para no ensuciar el calendario principal y para que el escaneo de
  vínculos sea barato. La lista de To Do es configurable; por
  defecto la lista principal, porque las categorías ya clasifican.
- La duración del evento es fija (30 min) salvo que el dueño la
  cambie en Calendar; no es un dato de la tarea.

## Sincronización y conflictos

**Mecanismo**: reconciliador por polling, sin webhooks (exigirían un
endpoint público, incompatible con correr en local). Corre al abrir
la interfaz, tras cada acción del dueño y cada ~60 s mientras la
interfaz esté abierta. Cada corrida: lee tareas de la lista y
eventos del calendario dedicado en una ventana amplia
(atrasado + próximos ~60 días), compara contra `hash_todo`/`hash_cal`
y aplica diferencias. Las escrituras desde nuestra interfaz van
directo a ambas APIs y actualizan los hashes, así el polling solo
recoge cambios hechos fuera.

**Detección de quién cambió**: comparación a tres bandas contra la
foto del último estado sincronizado.

- Cambió solo un lado → se propaga al otro.
- Cambiaron ambos el mismo campo → gana el dueño del campo según la
  tabla de autoridad; el conflicto se anota en un registro local y la
  interfaz muestra un aviso discreto. Nunca se bloquea esperando
  resolución manual: esto es un recordatorio, no contabilidad.
- Nada cambió → no se escribe nada (idempotencia; cero duplicados,
  como pide la spec).

**Casos concretos:**

- *Edita en la app oficial de To Do* (título, fecha, categoría,
  completa): el polling lo detecta y mueve/renombra el evento; si
  completó una recurrente, el evento salta a la nueva ocurrencia.
- *Edita en Google Calendar* (mueve el evento, cambia avisos): los
  avisos se quedan (Calendar manda ahí); si movió la hora, se
  actualiza el `dueDateTime` de la tarea. Si renombra el evento, el
  título de To Do manda y el resumen se restaura en la siguiente
  corrida, salvo que To Do no haya cambiado desde la foto y el
  cambio de Calendar sea el único: entonces se acepta como edición y
  se propaga a la tarea. (La regla a tres bandas ya cubre esto sin
  casos especiales.)
- *Borra en un lado*: el borrado se propaga al otro y queda
  tombstone local ~90 días para que una lectura vieja no resucite el
  par. Borrar el evento en Calendar borra también la tarea: es lo
  que la spec pide ("el cambio se refleja en To Do y en Calendar");
  si el dueño solo quiere quitar avisos, apaga los recordatorios en
  el alta/edición, no borra el evento.
- *Crea algo directo en To Do o en Calendar*: no se adopta
  automáticamente en la v1 (sin UUID no es nuestro). La franjita
  muestra solo tareas vinculadas; adoptar huérfanos puede ser un
  bead futuro con un botón explícito "adoptar".
- *Falla una API a mitad de un alta* (se creó la tarea, falló el
  evento): antes de crear se busca por UUID en ambos lados, así el
  reintento no duplica; el vínculo queda marcado "incompleto" y el
  reconciliador lo termina en la siguiente corrida. La interfaz
  muestra el error, no finge éxito.
- *Sin red*: la interfaz muestra la última foto con aviso de
  "sin conexión, datos de las HH:MM". No hay cola de escrituras
  offline en la v1; guardar sin red da error claro y se reintenta a
  mano. (La PWA en el teléfono sin laptop despierta igual: avisa,
  no inventa datos.)

## Pruebas contra la spec BDD en CI

- `spec/recordatorios.feature` se ejecuta tal cual con **godog**
  (Cucumber para Go). Las definiciones de pasos viven en `tests/`,
  fuera de `spec/`, que sigue congelado.
- Graph y Calendar se sustituyen por **servidores falsos en memoria**
  (`httptest`) que implementan solo los endpoints que usamos, con
  fixtures JSON sanitizados (formas reales de respuesta, datos
  inventados). Ningún token real toca CI jamás.
- Cada escenario de la spec mapea a pasos contra esos falsos más la
  API JSON propia; la interfaz se prueba con aserciones sobre el HTML
  servido y la API, sin navegador pesado en CI. Si un día se quiere
  prueba visual, Playwright como job opcional, no bloqueante.
- CI (GitHub Actions) en cada PR: `go vet`, `go test ./...`
  (incluye godog), compilación del binario, escaneo de secretos
  (gitleaks) y **guardia de spec**: el job falla si el PR toca
  `spec/` sin la etiqueta de OK del dueño. CI verde + revisión
  cruzada + Mayor fusiona, como mandan las reglas de la fábrica.

## Preguntas abiertas para el Mayor / el dueño

1. ¿Tailscale ya está en la laptop y el teléfono, o hay que
   instalarlo? Sin eso, el teléfono solo entra por LAN.
2. ¿La laptop suele estar despierta cuando se quiere consultar el
   teléfono? Si duerme mucho, la PWA sirve de poco fuera de casa y
   quizá baste con que los avisos lleguen por Calendar.
3. ¿Marcador visible en el cuerpo de la tarea de To Do, o vínculo
   solo local? (Recomiendo marcador: hace el sistema reparable.)
4. ¿Calendario dedicado "Recordatorios" sí, o eventos en el
   calendario principal?
