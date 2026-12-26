CREATE EXTENSION IF NOT EXISTS timescaledb;
---
SELECT create_hypertable('lecturas', by_range('hora', INTERVAL '7 days'), if_not_exists => true);
---
CREATE MATERIALIZED VIEW IF NOT EXISTS lecturas_hora
WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT caja, time_bucket('1 hour', hora) AS hora,
       min(suministro) AS suministro, max(retorno) AS retorno, count(*) AS lecturas
FROM lecturas GROUP BY 1, 2
WITH NO DATA;
---
-- Mira 60 días atrás porque una caja puede pasar semanas en el mar y mandar todo al llegar.
SELECT add_continuous_aggregate_policy('lecturas_hora', start_offset => INTERVAL '60 days',
    end_offset => INTERVAL '1 hour', schedule_interval => INTERVAL '10 minutes', if_not_exists => true);
