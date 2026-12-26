"""Escribe el tablero de Grafana. Editarlo aquí es más claro que en 400 líneas de JSON."""

import json
from pathlib import Path

BASE = {"type": "grafana-postgresql-datasource", "uid": "escarcha"}
COLORES = {
    "bien": ("En rango", "#4c9f70"),
    "calor": ("Calor", "#d1495b"),
    "frio": ("Frío", "#5b7bd5"),
    "sin_datos": ("No se sabe", "#b8c4cc"),
    "duda": ("No se sabe", "#b8c4cc"),
    "riesgo": ("En riesgo", "#d1495b"),
}
TRADUCIR = [
    {"type": "value", "options": {k: {"text": t, "color": c, "index": i} for i, (k, (t, c)) in enumerate(COLORES.items())}}
]


def panel(id, tipo, titulo, sql, x, y, w, h, formato="table", campos=None, opciones=None, ajustes=None, extra=None):
    return {
        "id": id, "type": tipo, "title": titulo, "datasource": BASE,
        "gridPos": {"x": x, "y": y, "w": w, "h": h},
        "targets": [{"refId": "A", "datasource": BASE, "format": formato, "rawQuery": True, "editorMode": "code", "rawSql": sql}],
        "fieldConfig": {"defaults": campos or {}, "overrides": ajustes or []},
        "options": opciones or {},
        **(extra or {}),
    }  # fmt: skip


def duracion(campo):
    """Horas y minutos completos: Grafana redondearía 7 h 45 min a «7 hours»."""
    return f"""to_char(make_interval(secs => ({campo})::int), 'FMHH24" h "FMMI" min"')"""


def ajuste(campo, **props):
    return {"matcher": {"id": "byName", "options": campo}, "properties": [{"id": k.replace("__", "."), "value": v} for k, v in props.items()]}


paneles = [
    panel(
        1, "table", "Viajes",
        f"""SELECT v.id AS "Viaje", v.caja AS "Caja", v.carga AS "Carga", v.resultado->>'estado' AS "Estado",
  {duracion("v.resultado->>'fuera_min'")} AS "Fuera de rango", {duracion("v.resultado->>'fuera_max'")} AS "Pudo ser hasta",
  {duracion("v.resultado->>'sin_datos'")} AS "Sin lecturas", CASE WHEN c.conectada THEN 'Sí' ELSE 'No' END AS "Con señal",
  s.desfase_s AS "Reloj adelantado"
FROM viajes v JOIN cajas c ON c.id = v.caja
LEFT JOIN LATERAL (SELECT max(desfase_s) AS desfase_s FROM series WHERE caja = v.caja) s ON true
WHERE v.inicio < $__timeTo() AND coalesce(v.fin, now()) > $__timeFrom()
ORDER BY (v.resultado->>'fuera_max')::int DESC, v.id""",
        0, 0, 24, 7,
        ajustes=[
            ajuste("Estado", mappings=TRADUCIR, custom__cellOptions={"type": "color-text"}),
            ajuste("Viaje", custom__width=80, custom__align="left"),
            ajuste("Reloj adelantado", unit="s", custom__align="left"),
        ],
    ),
    panel(
        2, "state-timeline", "Qué pasó y qué no se sabe",
        """SELECT to_timestamp(t.desde) AS "time", v.caja AS "Caja", t.clase AS "Estado"
FROM viajes v, jsonb_to_recordset(v.resultado->'tramos') AS t (clase text, desde bigint, hasta bigint)
WHERE t.hasta > $__unixEpochFrom() AND t.desde < $__unixEpochTo()
ORDER BY 1""",
        0, 7, 24, 7,
        campos={"displayName": "${__field.labels.Caja}", "mappings": TRADUCIR, "custom": {"fillOpacity": 90, "lineWidth": 0}},
        opciones={"showValue": "never", "mergeValues": True, "rowHeight": 0.8, "legend": {"showLegend": True, "placement": "bottom"}},
        # Un renglón por caja. Sin esto Grafana junta todas en uno.
        extra={"transformations": [{"id": "partitionByValues", "options": {"fields": ["Caja"], "keepFields": False, "naming": {"asLabels": True}}}]},
    ),
    panel(
        3, "timeseries", "Temperatura de $caja",
        """SELECT hora AS "time", retorno AS "Regreso", suministro AS "Entrada" FROM lecturas
WHERE caja = '$caja' AND $__timeFilter(hora) ORDER BY 1""",
        0, 14, 14, 10, "time_series",
        campos={"unit": "celsius", "custom": {"lineWidth": 2, "spanNulls": False, "insertNulls": 900000}},
        ajustes=[
            ajuste("Regreso", color={"mode": "fixed", "fixedColor": "#d1495b"}),
            ajuste("Entrada", color={"mode": "fixed", "fixedColor": "#5b7bd5"}),
        ],
    ),
    panel(
        4, "table", "Avisos",
        """SELECT a.supo AS "Se supo", a.paso AS "Pasó", v.caja AS "Caja", a.texto AS "Aviso"
FROM avisos a JOIN viajes v ON v.id = a.viaje ORDER BY a.id DESC LIMIT 100""",
        14, 14, 10, 10,
        ajustes=[*[ajuste(c, custom__width=110, unit="time:DD/MM HH:mm") for c in ("Se supo", "Pasó")], ajuste("Caja", custom__width=80), ajuste("Aviso", custom__cellOptions={"type": "auto", "wrapText": True})],
    ),
    panel(
        5, "timeseries", "Lo más caliente y lo más frío de cada hora en $caja",
        """SELECT hora AS "time", retorno AS "Lo más caliente", suministro AS "Lo más frío" FROM lecturas_hora
WHERE caja = '$caja' AND $__timeFilter(hora) ORDER BY 1""",
        0, 24, 24, 8, "time_series",
        campos={"unit": "celsius", "custom": {"lineWidth": 2, "lineInterpolation": "stepAfter", "insertNulls": 5400000}},
        ajustes=[
            ajuste("Lo más caliente", color={"mode": "fixed", "fixedColor": "#d1495b"}),
            ajuste("Lo más frío", color={"mode": "fixed", "fixedColor": "#5b7bd5"}),
        ],
    ),
]  # fmt: skip

tablero = {
    "uid": "viajes", "title": "Escarcha", "timezone": "America/Mexico_City", "schemaVersion": 41, "editable": True, "refresh": "10s",
    "time": {"from": "now-3d", "to": "now"},
    "templating": {"list": [{
        "name": "caja", "label": "Caja", "type": "query", "datasource": BASE, "refresh": 1,
        "query": "SELECT id FROM cajas ORDER BY id", "definition": "SELECT id FROM cajas ORDER BY id", "current": {},
    }]},
    "panels": paneles,
}  # fmt: skip

if __name__ == "__main__":
    ruta = Path(__file__).parent.parent / "grafana" / "tableros" / "viajes.json"
    ruta.write_text(json.dumps(tablero, ensure_ascii=False, indent=1) + "\n", encoding="utf-8", newline="\n")
