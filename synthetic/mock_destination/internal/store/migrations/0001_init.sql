-- mock_destination (Vellum Bank payment rail, SYNTHETIC; REQ-ENV-012). Forward-only.
CREATE TABLE clock (
    id  integer PRIMARY KEY CHECK (id = 1),
    now timestamptz NOT NULL
);

CREATE TABLE transfers (
    ref          text PRIMARY KEY,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    currency     text NOT NULL
);

-- Events are append-only. A duplicate delivery is a second row with the same event_id; delivery_seq is the order of delivery.
CREATE TABLE events (
    delivery_seq bigserial PRIMARY KEY,
    event_id     text NOT NULL CHECK (event_id <> ''),
    ref          text NOT NULL REFERENCES transfers (ref),
    kind         text NOT NULL CHECK (kind = 'STATUS'),
    status       text NOT NULL,
    effective_at timestamptz NOT NULL,
    visible_at   timestamptz NOT NULL
);
CREATE INDEX events_by_ref_visible ON events (ref, visible_at, delivery_seq);

CREATE FUNCTION refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'events are immutable' USING ERRCODE = 'restrict_violation';
END $$;
CREATE TRIGGER events_immutable BEFORE UPDATE OR DELETE ON events FOR EACH ROW EXECUTE FUNCTION refuse_change();
