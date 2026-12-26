CREATE TABLE IF NOT EXISTS cajas (
    id           text PRIMARY KEY CHECK (id ~ '^[A-Za-z0-9-]{1,32}$'),
    conectada    boolean NOT NULL DEFAULT false,
    ultima_senal timestamptz
);

-- Hasta qué lectura se guardó, sin saltos, de cada memoria que ha tenido una caja.
CREATE TABLE IF NOT EXISTS series (
    caja       text   NOT NULL REFERENCES cajas,
    serie      text   NOT NULL,
    guardado   bigint NOT NULL DEFAULT 0,
    danadas    int    NOT NULL DEFAULT 0,
    desfase_s  int    NOT NULL DEFAULT 0,
    PRIMARY KEY (caja, serie)
);

-- El número va en la llave: una lectura repetida choca consigo misma y no se guarda dos veces.
CREATE TABLE IF NOT EXISTS lecturas (
    caja       text        NOT NULL REFERENCES cajas,
    hora       timestamptz NOT NULL,
    serie      text        NOT NULL,
    num        bigint      NOT NULL,
    suministro real,
    retorno    real,
    llego      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (caja, hora, serie, num)
);

CREATE TABLE IF NOT EXISTS viajes (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    caja           text        NOT NULL REFERENCES cajas,
    carga          text        NOT NULL,
    minima         real        NOT NULL,
    maxima         real        NOT NULL CHECK (maxima > minima),
    tolerancia_min int         NOT NULL CHECK (tolerancia_min > 0),
    cada_min       int         NOT NULL CHECK (cada_min > 0),
    inicio         timestamptz NOT NULL,
    fin            timestamptz CHECK (fin > inicio),
    resultado      jsonb       NOT NULL DEFAULT '{"estado":"bien"}',
    revisado       timestamptz,
    revisar        boolean     NOT NULL DEFAULT true
);
CREATE INDEX IF NOT EXISTS viajes_caja ON viajes (caja, inicio);

CREATE TABLE IF NOT EXISTS avisos (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    viaje     bigint      NOT NULL REFERENCES viajes,
    supo      timestamptz NOT NULL DEFAULT now(),
    paso      timestamptz NOT NULL,
    estado    text        NOT NULL,
    texto     text        NOT NULL,
    entregado timestamptz
);
CREATE INDEX IF NOT EXISTS avisos_pendientes ON avisos (id) WHERE entregado IS NULL;
