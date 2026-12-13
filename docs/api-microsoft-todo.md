# API Microsoft To Do vía Microsoft Graph (bead-04)

Investigación 2026-12-12, fuentes oficiales de Microsoft Learn.
Alcance: app personal, un solo usuario, cuenta personal Microsoft
(Hotmail/Outlook/Live). Conclusión corta: **sí se puede**, con permiso
delegado `Tasks.ReadWrite`, sin permisos de aplicación y sin consentimiento
de administrador. El único trámite incómodo es registrar la app: hace falta
un tenant de Entra ID, y una cuenta personal sola no siempre trae uno.

## 1. Autenticación y registro de la app

### El problema del tenant

- Una cuenta personal Microsoft vive en el tenant restringido
  "Microsoft Services", donde **no se pueden registrar aplicaciones**.
  Para registrar hace falta un tenant propio de Entra ID.
- El quickstart oficial de registro pide como prerrequisito "una cuenta de
  Azure con suscripción activa" (la gratuita basta) y rol mínimo
  Application Developer en ese tenant.
- En la práctica hay reportes contradictorios en Microsoft Q&A: a algunos
  usuarios entrar a portal.azure.com con la cuenta personal les provisiona
  un directorio gratuito automáticamente; a otros les sale
  `AADSTS50020`/`AADSTS16000` y tienen que crear primero la cuenta gratuita
  de Azure (que crea el tenant y los deja como Global Administrator).
  Hay que verificarlo con la cuenta real del dueño antes de prometer nada.
- No se necesita pagar: el registro de apps es gratis y no hay que desplegar
  ningún recurso de Azure. La cuenta gratuita puede pedir tarjeta para
  verificar identidad (sin cargo si no se pasa a pago por uso).

### Registro recomendado

1. En el tenant propio: Entra ID → App registrations → New registration.
2. **Supported account types**: "Any Entra ID Tenant + Personal Microsoft
   accounts" (o "Personal accounts only"). Ojo: esto no se puede corregir
   después editando el manifest; si se crea single-tenant hay que recrearla.
3. Plataforma según dónde corra la app:
   - Local/escritorio/CLI: **Mobile and desktop applications**,
     redirect `http://localhost`. Cliente público, **sin client secret**.
   - Web propia (SPA): plataforma SPA con su redirect; auth code + PKCE.
   - Web con backend: plataforma Web + client secret en el servidor.
4. API permissions → Microsoft Graph → **Delegated**:
   `Tasks.ReadWrite`. Si se quieren crear categorías maestras (ver §4),
   añadir `MailboxSettings.ReadWrite`. `offline_access` para refresh token
   (MSAL lo pide solo en la mayoría de flujos).
5. Guardar el **Application (client) ID**. Nada de secretos en el repo.

### Flujo OAuth / MSAL

- Authority: `https://login.microsoftonline.com/consumers` para limitar a
  cuentas personales (coherente con el registro), o `common` si algún día
  se aceptan cuentas de trabajo/escuela.
- Flujo: authorization code con PKCE vía MSAL (public client en local,
  confidential si hay backend). Scopes:
  `https://graph.microsoft.com/Tasks.ReadWrite` + `offline_access`.
- Token cache de MSAL para renovar en silencio con el refresh token; el
  usuario solo se firma una vez (y cuando el refresh token expire/revoque).
- Permisos delegados de cuenta personal: las tablas oficiales de cada
  endpoint listan `Tasks.Read` / `Tasks.ReadWrite` como soportados para
  "Delegated (personal Microsoft account)". No se requiere admin consent
  para estos scopes en cuenta personal; el consentimiento lo da el propio
  usuario en la pantalla de login.
- **No usar permisos de aplicación** (`Tasks.ReadWrite.All`): son para
  acceso sin usuario, exigen consentimiento de administrador y no sirven
  con `/me`. Para un solo usuario, delegado es lo correcto y lo mínimo.

## 2. Endpoints (v1.0, base `https://graph.microsoft.com/v1.0`)

Listas (`todoTaskList`):

| Operación | Endpoint |
|---|---|
| Listar listas | `GET /me/todo/lists` |
| Crear lista | `POST /me/todo/lists` |
| Leer/actualizar/borrar lista | `GET/PATCH/DELETE /me/todo/lists/{listId}` |

- Cada lista trae `displayName`, `isOwner`, `isShared` y
  `wellknownListName`: `defaultList` (la lista "Tasks" integrada),
  `flaggedEmails` (correos marcados) o `none` (creada por el usuario).
  Las integradas no se pueden renombrar ni borrar.
- Recomendación: trabajar sobre la lista `defaultList` salvo que el dueño
  quiera una lista propia del sistema; descubrirla por
  `wellknownListName eq 'defaultList'`, nunca por nombre visible
  (depende del idioma de la cuenta).

Tareas (`todoTask`), siempre dentro de una lista:

| Operación | Endpoint |
|---|---|
| Listar tareas | `GET /me/todo/lists/{listId}/tasks` |
| Crear tarea | `POST /me/todo/lists/{listId}/tasks` |
| Leer tarea | `GET /me/todo/lists/{listId}/tasks/{taskId}` |
| Actualizar (incl. completar) | `PATCH /me/todo/lists/{listId}/tasks/{taskId}` |
| Borrar tarea | `DELETE /me/todo/lists/{listId}/tasks/{taskId}` |

- Listar soporta parámetros OData (`$filter`, `$top`, `$select`,
  `$orderby`) y paginación con `@odata.nextLink`. Hay que seguir el
  nextLink siempre; no asumir que una página trae todo.
- `todoTask` soporta **delta query** para cambios incrementales
  (altas/bajas/ediciones) y **open extensions** / extended properties
  para datos propios (ver §6). Útil para sincronizar sin barrer todo.
- El `id` de la tarea **cambia si se mueve de lista** (documentado).
  No mover tareas entre listas si el ID compartido depende de él.

## 3. Propiedades de la tarea que nos importan

| Propiedad | Tipo | Notas |
|---|---|---|
| `title` | string | Título. |
| `body` | itemBody | Notas (`content`, `contentType`). |
| `status` | enum | `notStarted`, `inProgress`, `completed`, `waitingOnOthers`, `deferred`. |
| `importance` | enum | `low`, `normal`, `high`. |
| `dueDateTime` | dateTimeTimeZone | Fecha de vencimiento. **Ver aviso abajo.** |
| `startDateTime` | dateTimeTimeZone | Inicio programado. Mismo aviso. |
| `reminderDateTime` | dateTimeTimeZone | Único recordatorio de To Do. |
| `isReminderOn` | boolean | Debe ir en `true` para que el aviso exista. |
| `recurrence` | patternedRecurrence | Ver §5. |
| `categories` | string[] | Nombres de categoría. Ver §4. |
| `completedDateTime` | dateTimeTimeZone | Lo pone el servicio al completar. |
| `createdDateTime` / `lastModifiedDateTime` | DateTimeOffset UTC | Para detectar cambios/conflictos. |

**Aviso importante — la hora en `dueDateTime` no sobrevive.** La doc de
v1.0 lo presenta como fecha+hora, pero el comportamiento real de To Do
(y la doc de conectores de Microsoft) es que `dueDateTime`/`startDateTime`
son **solo fecha**: la parte de hora se ignora/normaliza a medianoche.
La hora del día solo vive en `reminderDateTime`. Esto hay que verificarlo
con la cuenta real en la Fase 1, pero el diseño debe asumirlo:

- La **fecha** de la tarea vive en To Do (`dueDateTime`, día).
- La **hora** (09:00, 18:00…) vive en el evento de Google Calendar, que es
  donde la interfaz la muestra. Coherente con la spec: To Do guarda la
  tarea, Calendar guarda el cuándo con hora y los avisos múltiples.
- Si se pone recordatorio en To Do, sería uno solo (`reminderDateTime` +
  `isReminderOn`); los avisos múltiples de la spec van en Calendar. Mejor
  no duplicar: dejar el de To Do apagado salvo decisión contraria, para
  que el teléfono no avise dos veces.

Formato `dateTimeTimeZone`: `{ "dateTime": "2026-12-14T09:00:00",
"timeZone": "America/Los_Angeles" }` (hora local sin offset + zona).
Enviar siempre la zona explícita; y al leer, mandar header
`Prefer: outlook.timezone="America/Los_Angeles"` si se quieren las fechas
devueltas en esa zona, porque si no Graph puede devolverlas convertidas.

## 4. Categorías

- `todoTask.categories` es una colección de **strings**: cada uno debe
  corresponder al `displayName` de una `outlookCategory` definida por el
  usuario en su lista maestra de categorías de Outlook.
- La lista maestra se gestiona aparte:
  `GET/POST /me/outlook/masterCategories`,
  `PATCH/DELETE /me/outlook/masterCategories/{id}`, con permiso delegado
  **`MailboxSettings.ReadWrite`** (también soportado en cuenta personal).
  Cada categoría: `displayName` único e **inmutable** tras crearla, y
  `color` como preset (`preset0`…`preset24`, 25 colores). Solo se puede
  cambiar el color.
- Implicación: si la interfaz quiere crear categorías nuevas con color
  desde la app, hace falta ese scope extra. Si las categorías ya existen
  en la cuenta (creadas en To Do/Outlook), basta `Tasks.ReadWrite` para
  leerlas y asignarlas por nombre.
- Riesgo a verificar en vivo: qué pasa si se asigna un nombre que no
  existe en la lista maestra (hay reportes de que se acepta sin crear la
  categoría maestra, quedando sin color). No depender de eso: crear la
  categoría maestra primero o limitarse a las existentes.
- Los colores son presets de Outlook, no RGB libre: la interfaz debe
  mapear preset → color Fluxbox propio, no al revés.

## 5. Recurrencia y completar una recurrente

`recurrence` es un `patternedRecurrence` = `pattern` + `range`:

- `pattern.type`: `daily`, `weekly`, `absoluteMonthly`,
  `relativeMonthly`, `absoluteYearly`, `relativeYearly`.
  - `interval` (requerido): cada N días/semanas/meses/años.
  - `weekly`/`relative*`: `daysOfWeek` (+ `firstDayOfWeek` en weekly;
    `index` tipo `first`/`last` en relative).
  - `absoluteMonthly`/`absoluteYearly`: `dayOfMonth`; yearly además
    `month` (1–12).
- `range.type`: `endDate` (con `endDate`), `numbered` (con
  `numberOfOccurrences`) o `noEnd`. Incluye `startDate` y
  `recurrenceTimeZone`.

Mapeo directo con la spec: "cada día/semana/mes/año" =
`daily`/`weekly`/`absoluteMonthly`/`absoluteYearly` con `interval: 1`
(ajustable), `range.type: noEnd` por default, o `endDate`/`numbered`
si el dueño elige fin. Para weekly hay que mandar `daysOfWeek` con el
día elegido; para monthly/yearly, `dayOfMonth` (y `month`) de la fecha.

**Completar:** no hay endpoint `complete` en la API To Do v1.0 (ese era
del difunto Outlook Tasks). Se completa con
`PATCH .../tasks/{taskId}` y `{ "status": "completed" }`; el servicio
pone `completedDateTime`. En una tarea recurrente, el comportamiento de
To Do es que al completarla **nace la siguiente ocurrencia** según la
regla (la tarea "reaparece" con la nueva fecha; es el comportamiento
visible en la app y reportado en Q&A). Lo que la doc oficial **no**
garantiza es la mecánica exacta de IDs: hay reportes de terceros de que
el mismo ID rueda a la siguiente ocurrencia y se crea una copia
completada como historial. Eso afecta al ID compartido con Calendar:

- Tras completar una recurrente hay que **releer** la tarea (y/o listar)
  para saber su nueva fecha y confirmar si el ID se conservó, antes de
  mover el evento de Calendar. No asumir.
- Verificar en vivo en Fase 1 con una tarea de prueba: completar,
  listar, comparar IDs y fechas. Es el escenario BDD
  "Recurrencia se completa y renace"; hasta probarlo es riesgo abierto.

## 6. ID compartido con Google Calendar

`todoTask` soporta datos propios sin tocar campos visibles:

- **Open extensions** (`openTypeExtension`): propiedades sin tipo bajo un
  nombre único tipo DNS inverso, en la navegación `extensions`.
  Recomendado por Microsoft para datos personalizados.
- **Single-value extended properties**: también soportadas en
  `todoTask`/`todoTaskList` con `Tasks.ReadWrite` delegado (cuenta
  personal incluida), creables en el mismo POST/PATCH de la tarea.

Cualquiera de las dos sirve para guardar el ID del evento de Calendar
(y viceversa en Google). Preferir open extension por simplicidad;
verificar en vivo que sobrevive a completar/recurrencia y a ediciones
desde la app de To Do.

## 7. Límites y cuotas

- Global Graph: 130,000 peticiones / 10 s por app (todos los tenants).
  Irrelevante para un usuario.
- Límites de servicio Outlook por combinación app+buzón: 10,000
  peticiones / 10 min, 4 concurrentes, 150 MB de subida / 5 min.
  La tabla oficial lista recursos Outlook clásicos (incl. el difunto
  `outlookTask`) y `outlookCategory`; no publica una cifra específica
  para `todoTask`. Asumir ese orden de magnitud: sobra para esta app.
- Al exceder: HTTP 429 con header `Retry-After`. Cliente debe respetarlo
  con backoff, no reintentar de inmediato. Limitar concurrencia a ≤4.
- Sin cuota de costo: Graph no cobra por llamada; el registro de la app
  y el tenant gratuito no cuestan. El único posible cargo es si la
  cuenta de Azure se pasa a pago por uso y se despliegan recursos, cosa
  que este proyecto no necesita.

## 8. Riesgos y bloqueos

1. **Registro de app / tenant (bloqueo potencial, paso humano).**
   La cuenta personal puede no traer tenant y obligar a crear cuenta
   gratuita de Azure (posible verificación con tarjeta). Es un paso que
   solo puede hacer el dueño, una vez. Sin client ID no hay Fase 1.
   Verificar primero si portal.azure.com le provisiona directorio solo.
2. **Hora en `dueDateTime` se pierde.** Diseñar asumiendo fecha-solo en
   To Do y hora en Calendar (ver §3). Verificar en vivo.
3. **Mecánica de IDs al completar recurrente no documentada.**
   Releer tras completar; probar en vivo antes de cerrar el diseño de
   sincronización (bead-06).
4. **Categorías**: crearlas exige scope extra
   `MailboxSettings.ReadWrite`; nombres inmutables; colores preset, no
   RGB. Asignar nombres inexistentes tiene comportamiento dudoso.
5. **Un solo recordatorio en To Do.** Los avisos múltiples viven en
   Calendar por diseño; evitar doble aviso dejando el de To Do apagado.
6. **IDs inestables al mover de lista.** No mover tareas entre listas;
   si el dueño lo hace en la app de To Do, la sincronización debe
   re-enlazar por la extensión con el ID compartido, no por el task ID.
7. **Beta vs v1.0:** todo lo necesario está en v1.0. No usar `/beta`
   (sin soporte de producción) ni la API difunta de Outlook Tasks.
8. **Refresh token:** si se revoca o expira tras inactividad larga, toca
   re-login interactivo. La app debe detectarlo y pedirlo, no fallar en
   silencio. Tokens jamás en el repo (regla de `AGENTS.md`).

## Fuentes

- Recurso todoTask (v1.0): https://learn.microsoft.com/en-us/graph/api/resources/todotask?view=graph-rest-1.0
- Actualizar tarea (permisos cuenta personal): https://learn.microsoft.com/en-us/graph/api/todotask-update?view=graph-rest-1.0
- Leer tarea: https://learn.microsoft.com/en-us/graph/api/todotask-get?view=graph-rest-1.0
- Listar listas: https://learn.Microsoft.com/en-us/graph/api/todo-list-lists
- Recurso todoTaskList / wellknownListName: https://learn.microsoft.com/en-us/graph/api/resources/todotasklist?view=graph-rest-beta
- patternedRecurrence: https://learn.microsoft.com/en-us/graph/api/resources/patternedrecurrence?view=graph-rest-1.0
- recurrencePattern: https://learn.microsoft.com/en-us/graph/api/resources/recurrencepattern?view=graph-rest-1.0
- Recurrencia en Outlook (patrones/rangos): https://learn.microsoft.com/en-ie/graph/outlook-schedule-recurring-events
- Categorías outlookCategory: https://learn.microsoft.com/en-us/graph/api/resources/outlookcategory
- Crear categoría: https://learn.microsoft.com/en-us/graph/api/outlookuser-post-mastercategories?view=graph-rest-1.0
- Open extensions: https://learn.microsoft.com/en-us/graph/api/resources/opentypeextension
- Extended properties en todoTask: https://learn.microsoft.com/en-us/graph/api/singlevaluelegacyextendedproperty-post-singlevalueextendedproperties?view=graph-rest-1.0
- Registro de app en Entra ID: https://learn.microsoft.com/ar-sa/entra/identity-platform/quickstart-register-app
- Cuenta personal sin tenant (Q&A): https://learn.microsoft.com/en-us/answers/questions/6092396/cannot-access-microsoft-entra-with-my-outlook-acco
- Cuenta personal y directorio gratuito (Q&A): https://learn.microsoft.com/en-us/answers/questions/5794219/i-cant-login-to-to-use-azure-interaction-required
- Tarea recurrente que "reabre" al completarla (Q&A): https://learn.microsoft.com/en-us/answers/questions/5495743/microsoft-to-do-s-task-reopen-after-closing-withou
- Límites de throttling de Graph: https://learn.microsoft.com/en-us/graph/throttling-limits
- Conector To Do (hora ignorada en dueDateTime): https://learn.microsoft.com/en-us/connectors/todo
