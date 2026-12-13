# language: es
# CONGELADO 2026-12-12. Solo cambia con OK del dueño.
Característica: Una sola interfaz sobre To Do + Google Calendar

  Antecedentes:
    Dado que estoy conectado a Microsoft To Do y a Google Calendar

  Escenario: Alta en una sola pantalla
    Cuando creo una tarea "Pagar la renta" para el lunes a las 09:00
    Y elijo recurrencia "cada mes"
    Entonces existe una tarea en To Do con esa recurrencia
    Y existe un evento en Google Calendar ese lunes a las 09:00
    Y ambos quedan ligados por un ID compartido invisible para mí

  Escenario: Recordatorios con defaults sensibles
    Cuando abro el alta de una tarea nueva
    Entonces los recordatorios vienen en 1 semana, 1 día y 1 hora antes
    Y puedo ajustar cada uno, apagarlo, quitarlo o añadir otro
    Y al guardar, el evento de Calendar trae exactamente esos avisos

  Escenario: Semana ancha con pendientes dentro de cada día
    Dado que hay tareas esta semana
    Cuando abro la vista principal
    Entonces veo 7 columnas de día con rejilla de horas
    Y cada tarea aparece dentro de su día, a su hora, con su color de categoría
    Y puedo navegar a la semana anterior, la siguiente o regresar a hoy

  Escenario: Franjita de pendientes a la derecha
    Cuando abro la vista principal
    Entonces a la derecha hay una lista scrollable tipo To Do
    Y agrupa en Atrasado, Hoy, Mañana, Esta semana y Después
    Y lo atrasado nunca desaparece de la vista

  Escenario: Marcar hecho desde cualquier lado
    Dado una tarea pendiente
    Cuando la marco hecha en la franjita o en el calendario
    Entonces queda completada en To Do
    Y desaparece de pendientes sin borrarse del historial

  Escenario: Alta rápida con Enter
    Cuando escribo "Comprar fruta" en la franjita y doy Enter
    Entonces se crea la tarea para hoy a las 18:00 con aviso 1 hora antes

  Escenario: Clic en un día crea ahí
    Cuando hago clic en una columna de día
    Entonces el alta se abre con esa fecha ya puesta

  Escenario: Buscar y filtrar
    Cuando busco texto o elijo una categoría
    Entonces calendario y franjita muestran solo lo que coincide

  Escenario: Editar y borrar sin duplicar
    Dado una tarea seleccionada
    Cuando la edito o la borro
    Entonces el cambio se refleja en To Do y en Calendar
    Y nunca aparecen duplicados por la sincronización

  Escenario: Recurrencia se completa y renace
    Dada una tarea recurrente vencida hoy
    Cuando la marco hecha
    Entonces To Do genera la siguiente ocurrencia según su regla
    Y el evento de Calendar corresponde a la nueva fecha
