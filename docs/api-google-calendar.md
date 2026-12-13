# API de Google Calendar — investigación (bead-05)

Fecha: 2026-12-12. Fuentes: documentación oficial en
developers.google.com (URLs al final). Alcance: app personal de un solo
usuario que crea/edita/borra eventos con recordatorios múltiples y los
liga a tareas de Microsoft To Do con un ID compartido.

## Veredicto corto

Viable sin fricción mayor. La API cubre todo lo que pide la spec:
eventos CRUD, hasta **5 recordatorios por evento** (los defaults
1 semana / 1 día / 1 hora caben), recurrencia RRULE RFC 5545 y
`extendedProperties` para el ID compartido, buscable por API.
El único bloqueo real es de OAuth: en modo **Testing** el refresh token
caduca a los **7 días**; hay que publicar la app (producción, sin
verificar) para tokens longevos. Para uso personal eso es aceptable:
la verificación de Google tiene excepción explícita de uso personal.

## 1. OAuth 2.0: proyecto, consentimiento, tokens

### Alta en Google Cloud (una vez, lo hace el dueño)

1. Crear proyecto en Google Cloud Console.
2. Habilitar **Google Calendar API**
   (`gcloud services enable calendar-json.googleapis.com` o desde la
   consola: APIs & Services → Library → Google Calendar API → Enable).
3. Configurar la pantalla de consentimiento (Google Auth platform):
   nombre de la app, correo de soporte, audiencia **External**
   (cuenta Gmail personal; Internal solo existe dentro de una
   organización Workspace), y declarar los scopes.
4. Crear credencial OAuth 2.0:
   - **Desktop app** si la app corre local (redirect a localhost,
     flujo con navegador del sistema). Es el tipo del quickstart
     oficial.
   - **Web application** si corre en un servidor propio, con redirect
     URI exacta registrada.
   Descargar el JSON de credenciales; **jamás al repo** (regla de
   AGENTS.md: solo variables de entorno / bóveda).
5. Primer consentimiento con `access_type=offline` para obtener
   **refresh token**; `prompt=consent` solo cuando haga falta forzar
   uno nuevo (cambio de scopes o token perdido), no en cada login.

Nota: Google documenta un "personal mode" en la consola que crea un
cliente OAuth de un solo usuario, habilita servicios Workspace y se
salta pantalla de consentimiento y verificación, pero está descrito
para su CLI de agentes (`gwscli`, con flag de agente en el cliente).
No asumir que sirve para una app propia genérica; verificar en la
consola al momento del alta. La ruta segura es la manual de arriba.

### Testing vs producción (el punto crítico)

| Estado | Quién entra | Refresh token | Avisos |
|---|---|---|---|
| Testing (External) | Solo test users en allowlist (máx. 100) | **Caduca a los 7 días** → `invalid_grant`, re-consentir cada semana | UI de "app en testing" |
| Producción, sin verificar | Cualquier cuenta, tope duro de 100 usuarios totales | Longevo (ver abajo) | Pantalla de app no verificada ("Danger UI") para scopes sensibles; nombre/logo no se muestran |
| Producción, verificada | Sin tope | Longevo | Sin avisos; proceso de revisión de Google |

Para un solo usuario: **publicar a producción sin verificar** es la
ruta práctica. La pantalla de advertencia se atraviesa una vez
(Avanzado → continuar) y el tope de 100 usuarios no estorba. La
verificación formal tiene excepción de **uso personal** (solo tú, o
pocas personas conocidas personalmente; la política lo define como no
compartida o <100 personas conocidas), así que no hay que someterse a
revisión mientras la app no se haga pública.

### Vida del refresh token en producción

No caduca por calendario, pero puede morir por: revocación del
usuario, **6 meses sin uso**, límite de 100 refresh tokens vivos por
cuenta y cliente (al pasarse, el más viejo se invalida en silencio),
o acceso temporal concedido y vencido. El código debe anticipar
`invalid_grant` y pedir re-consentimiento con un mensaje claro, no
fallar en silencio. Access tokens: ~1 hora, se renuevan con el
refresh token. Ojo extra: clientes OAuth inactivos 6 meses pueden
ser borrados por Google (restaurables 30 días); usar la app de vez
en cuando lo evita.

Si la cuenta es Google Workspace (no Gmail personal), un admin puede
bloquear/limitar la app aunque esté publicada; verificar qué tipo de
cuenta es antes de diseñar el alta.

## 2. Scopes

Pedir el mínimo. Opciones relevantes:

| Scope | Alcance | Cuándo |
|---|---|---|
| `.../auth/calendar.events` | Ver y editar eventos en **todos** tus calendarios | Recomendado por compatibilidad total |
| `.../auth/calendar.events.owned` | Ver/crear/cambiar/borrar eventos solo en calendarios **tuyos** | Más angosto; basta si todo va al primario o a calendarios propios |
| `.../auth/calendar.app.created` | Crear calendarios secundarios y gestionar eventos solo en ellos | Si se decide un calendario dedicado "Recordatorios" creado por la app: mínimo privilegio real |
| `.../auth/calendar.calendarlist.readonly` | Ver la lista de calendarios | Solo si la UI deja elegir calendario destino |
| `.../auth/calendar.settings.readonly` | Ver ajustes (zona horaria, etc.) | Opcional, si se lee la zona del usuario |
| `.../auth/calendar` | Todo, incl. compartir y borrar calendarios | **No pedir**: excesivo |

Los scopes de Calendar son **sensibles** (lectura de eventos es el
ejemplo que da Google): en producción sin verificar disparan la
pantalla de advertencia, pero con la excepción de uso personal no
exigen revisión. Decisión para el arquitecto (bead-06): primario con
`calendar.events.owned` vs calendario dedicado con
`calendar.app.created`. El dedicado aísla los eventos-tarea del resto
del calendario y reduce el scope, pero el dueño debe tener ese
calendario visible para ver los avisos en la app de Google.

## 3. Eventos: CRUD

Base: `https://www.googleapis.com/calendar/v3`. `calendarId` puede ser
`primary` para el calendario principal del usuario autenticado.

| Operación | Método |
|---|---|
| Listar | `GET /calendars/{calendarId}/events` (`timeMin`, `timeMax`, `singleEvents=true` para expandir recurrentes, `orderBy=startTime`, `q` búsqueda de texto, `privateExtendedProperty` filtro) |
| Leer uno | `GET /calendars/{calendarId}/events/{eventId}` |
| Crear | `POST /calendars/{calendarId}/events` — solo `start` y `end` son obligatorios |
| Editar parcial | `PATCH /calendars/{calendarId}/events/{eventId}` — campos no enviados quedan; **arrays enviados reemplazan** el array completo. Nota: cada patch consume 3 unidades de cuota según la referencia; preferir get+update si importa |
| Editar total | `PUT .../events/{eventId}` — reemplaza el recurso entero |
| Borrar | `DELETE .../events/{eventId}` |
| Instancias de una serie | `GET .../events/{eventId}/instances` |

`start`/`end`: `dateTime` RFC 3339 con offset + `timeZone` IANA
(recomendado; obligatorio en la práctica para recurrentes, define en
qué zona se expande la regla), o `date` para todo el día (fin
exclusivo). Guardar el `id` que devuelve Google junto al ID
compartido; es la llave para editar/borrar sin buscar.

Sincronización incremental: `events.list` devuelve `nextSyncToken`;
repetir con `syncToken` trae solo cambios (incluidos borrados). Si el
token caduca, Google responde **410 Gone** y toca resync completo.
Con `syncToken` no se pueden combinar `timeMin/timeMax/q/
privateExtendedProperty/...`: la query debe ser idéntica a la inicial.
Para esta app (un usuario, pocos eventos) puede bastar listar la
ventana visible; el syncToken queda como optimización si se cachea.

## 4. Recordatorios múltiples

Exactamente lo que la spec necesita:

```json
"reminders": {
  "useDefault": false,
  "overrides": [
    {"method": "popup", "minutes": 10080},
    {"method": "popup", "minutes": 1440},
    {"method": "popup", "minutes": 60}
  ]
}
```

- `useDefault: false` + `overrides` reemplaza los defaults del
  calendario. Overrides solo se aceptan con `useDefault=false`.
  `overrides` vacío con `useDefault=false` = **sin avisos**.
  Volver a `useDefault: true` restaura los defaults.
- **Máximo 5 overrides** por evento.
- `minutes`: entero **0 a 40320** (4 semanas). 0 = al momento.
  Los defaults de la spec: 1 semana = 10080, 1 día = 1440,
  1 hora = 60. Todo dentro de rango; nada mayor a 4 semanas es
  posible (la UI debe topar ahí).
- `method`: `popup` (móvil y web) o `email`. No hay SMS en la API
  v3 actual.
- Los recordatorios son privados del usuario autenticado, no se
  comparten con invitados. Sin invitados en esta app, irrelevante.

## 5. Recurrencia (RRULE)

Campo `recurrence`: array de strings RFC 5545 (`RRULE`, `RDATE`,
`EXDATE`). `start`/`end` definen la primera ocurrencia; DTSTART no
va en el array. Ejemplos para los defaults de la UI:

- Cada día: `RRULE:FREQ=DAILY`
- Cada semana: `RRULE:FREQ=WEEKLY` (opcional `BYDAY=MO,TU,...`)
- Cada mes: `RRULE:FREQ=MONTHLY`
- Cada año: `RRULE:FREQ=YEARLY`
- Cada N: `INTERVAL=N`; fin: `COUNT=n` o `UNTIL=fecha`
- Excluir una ocurrencia: `EXDATE` con la fecha/hora exacta de la
  instancia; añadir una extra: `RDATE`.

Con `singleEvents=true` la lista expande la serie en instancias
(cada una con `recurringEventId` apuntando a la serie). Editar/borrar
una instancia vs la serie completa son operaciones distintas: hay
que decidir siempre cuál se toca.

**Tensión de diseño con la spec** (para bead-06): el escenario
"Recurrencia se completa y renace" dice que To Do genera la siguiente
ocurrencia y el evento corresponde a la nueva fecha. Dos modelos:

1. **Espejo RRULE**: el evento de Google lleva la misma regla que
   To Do. Avisos automáticos en cada ocurrencia, pero completar en
   To Do no apaga la instancia de Google de hoy; si el dueño se
   atrasa, Google sigue avisando de una ocurrencia ya hecha o
   vencida, y editar una sola ocurrencia exige excepciones.
2. **Solo siguiente ocurrencia**: el evento es único, siempre la
   próxima fecha según To Do; al completar, se mueve/crea el de la
   siguiente. Un solo evento vivo por tarea, ID compartido estable,
   cero excepciones. Pierde la vista de ocurrencias futuras en el
   calendario de Google más allá de la próxima.

El modelo 2 encaja mejor con "To Do manda, Calendar avisa" y con el
escenario congelado tal como está escrito. Decisión del Mayor/
arquitecto, no de este bead.

## 6. ID compartido con To Do: extendedProperties

```json
"extendedProperties": {
  "private": {
    "recordatorios.todoTaskId": "<id de la tarea en To Do>",
    "recordatorios.todoListId": "<id de la lista>",
    "recordatorios.version": "1"
  }
}
```

- `private`: solo en la copia del evento de este calendario.
  `shared`: se propaga a copias de invitados. Sin invitados, usar
  **private**.
- Buscable: `events.list?privateExtendedProperty=recordatorios.todoTaskId=<id>`
  encuentra el evento desde la tarea sin guardar estado local.
  Repetible para exigir varias propiedades a la vez. Ojo: ese filtro
  no se puede combinar con `syncToken`.
- Es la red anti-duplicados de la spec: antes de crear, buscar por
  propiedad; si existe, actualizar ese. Como `patch` reemplaza
  arrays/objetos enviados, al editar hay que reenviar
  `extendedProperties` completas para no perder el ID.
- No documenté límites de tamaño/cantidad de propiedades en las
  fuentes revisadas; con 2–3 claves cortas no debería importar,
  pero conviene probarlo en bead-09.

## 7. Cuotas

- **10,000 peticiones/minuto por proyecto** y **600/minuto por
  usuario por proyecto** (ventana deslizante). Para un usuario es
  inalcanzable en uso normal.
- Tier estándar: sin costo y sin cuenta de facturación. Google está
  moviendo las APIs de Workspace a tiers: desde el 2026-11-24 rige
  el modelo Standard/Scaled y el 2027-04-01 se aplica facturación
  en Scaled tras la cuota diaria sin cargo (1,000,000 respuestas 2xx
  al día por cuenta de facturación). En Standard no hay cargos.
  Esta app no necesita Scaled jamás.
- Límites operativos aparte: escribir muy seguido al mismo
  calendario puede disparar throttling aunque sobre cuota.
  Implementar backoff exponencial truncado ante 403/429
  `usageLimits`, como recomienda la guía oficial.

## 8. Riesgos y bloqueos

1. **Testing = re-consentir cada 7 días.** Es EL bloqueo si nadie
   publica la app. Mitigación: publicar a producción sin verificar
   (excepción de uso personal, tope 100 usuarios irrelevante,
   pantalla de advertencia una sola vez). Decisión y clic del dueño
   en su consola.
2. **Tipo de cuenta desconocido.** Gmail personal: ruta de arriba.
   Workspace: un admin puede bloquear la app; y la audiencia
   Internal solo aplica dentro de la organización. Confirmar antes
   del alta.
3. **Modelo de recurrencia sin decidir** (espejo RRULE vs solo
   siguiente ocurrencia). Afecta bead-10/11 directamente; ver §5.
4. **Topes duros de recordatorios**: 5 por evento, máximo 4 semanas
   antes. La UI no debe prometer más (la spec pide 3 defaults +
   añadir otros: topar el botón "+" en 5).
5. **Primario vs calendario dedicado**: cambia scope, visibilidad
   de avisos en la app de Google y qué tan sucio queda el
   calendario principal. Decisión bead-06 con el dueño.
6. **Refresh token mortal**: revocación, 6 meses sin uso, cliente
   OAuth borrado por inactividad. La app debe detectar
   `invalid_grant` y guiar el re-consentimiento; tokens solo en
   bóveda/variables de entorno, nunca en git.
7. **Zona horaria y DST**: guardar siempre `timeZone` IANA junto al
   `dateTime`; una tarea "cada semana 09:00" debe seguir a las
   09:00 locales tras el cambio de horario. Probarlo en CI.
8. **Cambios de cuota 2027**: en Standard no hay cargo; solo
   vigilar que el proyecto no quede enrolado en Scaled por error.

Sin bloqueos de API: todo lo que pide `spec/recordatorios.feature`
del lado Google es implementable tal cual.

## Fuentes (oficiales)

- Scopes de Calendar:
  https://developers.google.com/workspace/calendar/api/auth
- Lista general de scopes y sensibilidad:
  https://developers.google.com/identity/protocols/oauth2/scopes
- Quickstart (alta, consentimiento, credencial desktop):
  https://developers.google.com/workspace/calendar/api/quickstart/python
- Habilitar APIs:
  https://developers.google.com/workspace/guides/enable-apis
- Estados de la app OAuth (testing/producción, topes):
  https://developers.google.com/identity/protocols/oauth2/production-readiness/overview
- Verificación de scopes sensibles y excepción uso personal:
  https://developers.google.com/identity/protocols/oauth2/production-readiness/sensitive-scope-verification
- OAuth 2.0 general y expiración de refresh tokens:
  https://developers.google.com/identity/protocols/oauth2
- Crear eventos (con ejemplo de reminders):
  https://developers.google.com/workspace/calendar/api/guides/create-events
- Recordatorios y notificaciones:
  https://developers.google.com/workspace/calendar/api/concepts/reminders
- Calendarios y eventos recurrentes (RRULE/RDATE/EXDATE):
  https://developers.google.com/workspace/calendar/api/concepts/events-calendars
- Referencia events.list (filtros, syncToken, extendedProperty):
  https://developers.google.com/workspace/calendar/api/v3/reference/events/list
- Referencia events.update (reminders, extendedProperties):
  https://developers.google.com/workspace/calendar/api/v3/reference/events/update
- Sincronización incremental:
  https://developers.google.com/workspace/calendar/api/guides/sync
- Cuotas:
  https://developers.google.com/workspace/calendar/api/guides/quotas
- Tiers de uso 2026–2027:
  https://developers.google.com/workspace/guides/quota-usage-tiers
- Referencia general de la API:
  https://developers.google.com/workspace/calendar/api/v3/reference
- Personal mode (contexto gwscli, verificar aplicabilidad):
  https://developers.google.com/workspace/guides/workspace-cli
