-- mock_record (the record service of the tel pack, SYNTHETIC): versioned records and the effects applied to them. The database refuses a delete of a record, any change to or removal of an effect,
-- and a second effect for the same key, slot or original (REQ-ENV-013, INV-33).
CREATE TABLE records (
  record_id  text PRIMARY KEY,
  kind       text NOT NULL CHECK (kind IN ('subscriber', 'bundle')),
  facts      jsonb NOT NULL,
  version    integer NOT NULL CHECK (version >= 1),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE SEQUENCE effect_ref_seq;

CREATE TABLE effects (
  idempotency_key text PRIMARY KEY,
  payload_hash    text NOT NULL,
  command         text NOT NULL,
  subject         text NOT NULL REFERENCES records (record_id),
  slot_key        text NOT NULL,
  effect_ref      text NOT NULL,
  applied_at      text NOT NULL, -- the SYNTHETIC clock's reading when the effect was applied (contract: Effect.applied_at)
  seq             bigint GENERATED ALWAYS AS IDENTITY,
  created_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT effects_slot_key_uq UNIQUE (slot_key),
  CONSTRAINT effects_original_uq UNIQUE (subject, command),
  CONSTRAINT effects_effect_ref_uq UNIQUE (effect_ref)
);
CREATE INDEX effects_subject_idx ON effects (subject, seq);

CREATE TABLE synthetic_clock (id integer PRIMARY KEY CHECK (id = 1), ticks bigint NOT NULL);
INSERT INTO synthetic_clock (id, ticks) VALUES (1, 0);

CREATE FUNCTION refuse_change() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION '% on % is not allowed', TG_OP, TG_TABLE_NAME;
END $$ LANGUAGE plpgsql;
CREATE TRIGGER effects_immutable BEFORE UPDATE OR DELETE ON effects FOR EACH ROW EXECUTE FUNCTION refuse_change();
CREATE TRIGGER effects_no_truncate BEFORE TRUNCATE ON effects FOR EACH STATEMENT EXECUTE FUNCTION refuse_change();
CREATE TRIGGER records_no_delete BEFORE DELETE ON records FOR EACH ROW EXECUTE FUNCTION refuse_change();
