# Beads (ledger de trabajo)

## Fase 0 — cimientos
- [x] bead-01 Mock aprobado por el dueño (2026-12-12)
- [x] bead-02 Spec BDD congelada (`spec/recordatorios.feature`)
- [ ] bead-03 Repo privado en GitHub + CI — BLOQUEADO: la app de Muse
      no está instalada / sin permiso de crear repos (403). El dueño crea
      el repo vacío `recordatorios` y lo selecciona en la instalación.
- [x] bead-04 Investigación API Microsoft Graph (`docs/api-microsoft-todo.md`):
      cuenta personal sí, Tasks.ReadWrite + PKCE; dueDateTime pierde la
      hora (hora y avisos viven en Calendar); completar recurrente genera
      la siguiente. Riesgo: registrar la app puede pedir cuenta Azure gratis.
- [x] bead-05 Investigación API Google Calendar (`docs/api-google-calendar.md`):
      publicar app a producción sin verificar (uso personal) o el token
      caduca cada 7 días; máximo 5 recordatorios/evento, hasta 4 semanas
      antes; ID compartido en extendedProperties.private, buscable.
- [x] bead-06 Arquitectura (`docs/arquitectura.md`): servidor local en la
      Slackware, un binario Go stdlib, PWA por Tailscale, tokens cifrados
      locales, evento espejo no recurrente, autoridad por campo.

## Fase 1 — esqueleto
- [x] bead-07 Esqueleto: servidor Go stdlib + interfaz del mock + API JSON
      con datos falsos, `go test ./...` verde. En revisión cruzada.
- [x] bead-07b Arreglos de revisión cruzada: H1 (guard Host/Origin/
      Content-Type + cabeceras de seguridad), M1 (editar no desmarca,
      UI y Store), M2 (alta limpia), M4 (fecha/hora validada con
      mensaje), M6 (aviso bind no-loopback, `-allow-hosts`), B1 (JSON
      con basura rechazado), B2 (recordatorios duplicados rechazados),
      B6 (timeouts HTTP). Pruebas en `security_test.go`, suite verde.
      Quedan fuera: M3, M5, B3–B5, B7, B8.
- [ ] bead-08 Auth Microsoft + leer tareas reales
- [ ] bead-09 Auth Google + leer eventos reales
- [ ] bead-10 Alta/edición/borrado escribiendo en ambos sistemas
- [ ] bead-11 Marcar hecho + recurrencia de punta a punta
- [ ] bead-12 Pruebas contra la spec BDD en CI
