# Reglas de la fábrica

- El Mayor (WQ3) coordina, revisa y fusiona. Los polecats implementan.
- `spec/` está CONGELADO. Ningún agente lo edita. Si un escenario parece
  equivocado, se reporta al Mayor; no se ajusta la prueba al código.
- Trabajo en ramas cortas, PRs chicos, un bead por PR.
- Revisión cruzada obligatoria: el revisor es otro agente/modelo.
- Nunca auto-merge. CI verde + revisión + Mayor fusiona.
- Secretos fuera del repo: tokens OAuth de Microsoft/Google jamás en git,
  ni en issues, ni en logs. Solo variables de entorno / bóveda.
- La interfaz es minimalista estilo Fluxbox. Nada de frameworks pesados
  sin justificarlo en el PR.
