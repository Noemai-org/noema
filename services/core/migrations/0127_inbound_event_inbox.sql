-- 0127: the inbox of inbound events and the triggers of a waiting investigation (OUT-04; PERD REQ-API-008, REQ-RCV-004, REQ-RES-005, REQ-EXE-006; SoT INV-12, INV-19, INV-20, INV-30; EC-E07, EC-S16, EC-S21,
-- EC-X17, EC-T01). Forward-only: never edited after merge. Tier 1: SR reads it, and one independent read of the migration is needed (A685). The number is a claim (A34); a gap is accepted by `Migrate`.
--
-- An inbound event is a hint to read the source again and never a fact: this table holds no value of the event's payload, only what it named and a hash of its bytes. Nothing decides from it.
-- `inbound_event` has one row per logical event of a source (REQ-API-008): a repeat, whatever its delivery, finds the row. A row is inserted open and is settled once, with what became of it; every other
-- column never changes. `wait_trigger` has one row for each time an investigation left WAITING because of a notice or because its time came: it is written in the transaction that moves the row, so a process
-- that stops before the evaluation ran finds what it owes. It is insert-only. `wait_time` has the time Trust named when it answered WAIT, for the version that waits, written in the transaction that begins the
-- wait: Trust's recorder keeps no Decision Record of a WAIT whose policy was not evaluated (A578, A795), so this row is the only place that time is kept. It says when to ask Trust again and nothing else.
-- All are the orchestrator's: orchestrator_rw reads and writes them for the login's own tenant (forced row security over decision_login_tenant(), as investigation in 0025). No other power has a privilege.

CREATE TABLE inbound_event (
  tenant_id        text        NOT NULL REFERENCES tenant (tenant_id),
  inbound_event_id text        NOT NULL CHECK (inbound_event_id ~ '^ibe_[0-9A-Za-z]{2,32}$'),
  seq              bigint      NOT NULL GENERATED ALWAYS AS IDENTITY, -- the order of arrival, which no clock can turn round
  source           text        NOT NULL CHECK (source ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$'),
  event_id         text        NOT NULL CHECK (length(event_id) BETWEEN 1 AND 128),
  event_type       text        NOT NULL CHECK (event_type ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$'),
  occurred_at      timestamptz NOT NULL,
  received_at      timestamptz NOT NULL,
  subject_ref      text        NOT NULL CHECK (subject_ref ~ '^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$'),
  body_hash        text        NOT NULL CHECK (body_hash ~ '^sha256:[0-9a-f]{64}$'),
  disposition      text        CHECK (disposition IN ('TRIGGERED', 'NOT_WAITING', 'NO_SUBJECT')),
  settled_at       timestamptz,
  PRIMARY KEY (tenant_id, inbound_event_id),
  CONSTRAINT inbound_event_once UNIQUE (tenant_id, source, event_id),
  CONSTRAINT inbound_event_settled CHECK ((disposition IS NULL) = (settled_at IS NULL))
);
CREATE INDEX inbound_event_open_idx ON inbound_event (tenant_id, subject_ref, seq) WHERE disposition IS NULL;

CREATE FUNCTION inbound_event_guard() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    IF NEW.disposition IS NOT NULL THEN
      RAISE EXCEPTION 'inbound_event: a new event is open' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NEW;
  END IF;
  IF OLD.disposition IS NOT NULL OR NEW.disposition IS NULL
     OR (to_jsonb(NEW) - 'disposition' - 'settled_at') IS DISTINCT FROM (to_jsonb(OLD) - 'disposition' - 'settled_at') THEN
    RAISE EXCEPTION 'inbound_event: an event is settled once and nothing else of it changes' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION inbound_event_guard() FROM PUBLIC;
CREATE TRIGGER inbound_event_guard BEFORE INSERT OR UPDATE ON inbound_event FOR EACH ROW EXECUTE FUNCTION inbound_event_guard();
CREATE TRIGGER inbound_event_no_delete BEFORE DELETE ON inbound_event FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER inbound_event_no_truncate BEFORE TRUNCATE ON inbound_event FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

CREATE TABLE wait_trigger (
  tenant_id        text        NOT NULL REFERENCES tenant (tenant_id),
  investigation_id text        NOT NULL,
  state_version    bigint      NOT NULL CHECK (state_version >= 1), -- the version the row has once it left WAITING
  cause            text        NOT NULL CHECK (cause IN ('NOTICE', 'DEADLINE')),
  inbound_event_id text,
  triggered_at     timestamptz NOT NULL,
  PRIMARY KEY (tenant_id, investigation_id, state_version),
  CONSTRAINT wait_trigger_investigation_fkey FOREIGN KEY (tenant_id, investigation_id) REFERENCES investigation (tenant_id, investigation_id),
  CONSTRAINT wait_trigger_event_fkey FOREIGN KEY (tenant_id, inbound_event_id) REFERENCES inbound_event (tenant_id, inbound_event_id),
  CONSTRAINT wait_trigger_names_its_notice CHECK ((cause = 'NOTICE') = (inbound_event_id IS NOT NULL))
);
CREATE TRIGGER wait_trigger_immutable BEFORE UPDATE OR DELETE ON wait_trigger FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER wait_trigger_no_truncate BEFORE TRUNCATE ON wait_trigger FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

CREATE TABLE wait_time (
  tenant_id        text        NOT NULL REFERENCES tenant (tenant_id),
  investigation_id text        NOT NULL,
  state_version    bigint      NOT NULL CHECK (state_version >= 1), -- the version the row has while it waits
  reevaluate_at    timestamptz NOT NULL,
  PRIMARY KEY (tenant_id, investigation_id, state_version),
  CONSTRAINT wait_time_investigation_fkey FOREIGN KEY (tenant_id, investigation_id) REFERENCES investigation (tenant_id, investigation_id)
);
CREATE TRIGGER wait_time_immutable BEFORE UPDATE OR DELETE ON wait_time FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER wait_time_no_truncate BEFORE TRUNCATE ON wait_time FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON inbound_event, wait_trigger, wait_time FROM PUBLIC;
GRANT SELECT, INSERT ON inbound_event, wait_trigger, wait_time TO orchestrator_rw;
GRANT UPDATE (disposition, settled_at) ON inbound_event TO orchestrator_rw;

ALTER TABLE inbound_event ENABLE ROW LEVEL SECURITY;
ALTER TABLE inbound_event FORCE ROW LEVEL SECURITY;
CREATE POLICY inbound_event_tenant ON inbound_event FOR ALL TO orchestrator_rw USING (tenant_id = decision_login_tenant()) WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE wait_trigger ENABLE ROW LEVEL SECURITY;
ALTER TABLE wait_trigger FORCE ROW LEVEL SECURITY;
CREATE POLICY wait_trigger_tenant ON wait_trigger FOR ALL TO orchestrator_rw USING (tenant_id = decision_login_tenant()) WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE wait_time ENABLE ROW LEVEL SECURITY;
ALTER TABLE wait_time FORCE ROW LEVEL SECURITY;
CREATE POLICY wait_time_tenant ON wait_time FOR ALL TO orchestrator_rw USING (tenant_id = decision_login_tenant()) WITH CHECK (tenant_id = decision_login_tenant());

-- The read these need: the investigations about a subject.
CREATE INDEX admitted_intent_subject_idx ON admitted_intent (tenant_id, subject_ref, correlation_id) WHERE subject_ref IS NOT NULL;
