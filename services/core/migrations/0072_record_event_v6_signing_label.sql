-- 0072: the signing label of record-event.v6 (BEN-39 P1d; Architect ruling A1680; REQ-AUD-006, REQ-AUD-001; INV-10, INV-11; DEC-2026-11-01 D6, D13; AGENT-15). Forward-only: 0019 is
-- not edited, and no CREATE ROLE here.
--
-- A1680: "a distinct signing label for the new record major. Old v3, v4 and v5 rows must verify unchanged." record_event_verify (0019) is replaced, under the same name, owner and
-- privileges, by a body that differs in one statement: the domain tag the Ed25519 signature is checked over is chosen by the signed document's schema_version. A version of
-- major 6 ('^6\.') is checked under `noema/record-event/v6\n`, the record-event tag with the major; every other version, v3, v4 and v5 included, is checked under
-- `noema/record-event/v1\n` exactly as 0019 checked it. Every other check of 0019 is unchanged, statement for statement. The trigger runs on INSERT only, so no stored row is
-- read again: every stored row keeps the signature it was stored with, and the chain verifier (record/verify) and the offline verifier (record/bundle) check a stored v3 or v4
-- row under the existing tag, as before (execution/signing.RecordEventTagFor makes the same choice in Go). No row of major 6 exists before this migration: nothing wrote
-- record-event.v6 before BEN-39 P1d, whose chain writer this migration ships with.

CREATE OR REPLACE FUNCTION public.record_event_verify() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE doc jsonb; msg bytea; v_at timestamptz;
BEGIN
  IF NEW.signed_jcs IS NULL OR NEW.sig_key_id IS NULL OR NEW.sig_value IS NULL THEN
    RAISE EXCEPTION 'signature not verified: the signed bytes or the signature are missing' USING ERRCODE = 'NS001';
  END IF;
  BEGIN
    doc := pg_catalog.convert_from(NEW.signed_jcs, 'UTF8')::jsonb;
  EXCEPTION WHEN others THEN
    RAISE EXCEPTION 'signature not verified: the signed bytes are not a JSON document' USING ERRCODE = 'NS001';
  END;
  IF jsonb_typeof(doc) <> 'object' OR doc ? 'sig' OR doc ? 'hash' THEN
    RAISE EXCEPTION 'signature not verified: the signed document must be an object without sig and without hash' USING ERRCODE = 'NS001';
  END IF;
  -- The signed instant is a timestamp, or the signature fails (same rule as the receipt trigger of 0013).
  IF (doc ->> 'at') IS NULL THEN
    RAISE EXCEPTION 'signature not verified: the signed document has no at' USING ERRCODE = 'NS001';
  END IF;
  BEGIN
    v_at := (doc ->> 'at')::timestamptz;
  EXCEPTION WHEN others THEN
    RAISE EXCEPTION 'signature not verified: the signed at is not a timestamp' USING ERRCODE = 'NS001';
  END;
  -- The stored body is the signed document, and the signed document names this row's own position and emitter (D7).
  IF NEW.body IS DISTINCT FROM doc
     OR jsonb_typeof(doc -> 'seq') IS DISTINCT FROM 'number'
     OR (doc ->> 'tenant_id') IS DISTINCT FROM NEW.tenant_id
     OR (doc ->> 'event_id') IS DISTINCT FROM NEW.event_id
     OR (doc ->> 'prev_hash') IS DISTINCT FROM NEW.prev_hash
     OR (doc ->> 'written_by') IS DISTINCT FROM NEW.written_by
     OR (doc ->> 'seq') IS DISTINCT FROM NEW.seq::text
     -- D8 check 3 (SR on noema#263): the typed columns the Record serves are the fields of the document that was signed. payload_hash is compared as text; the
     -- database cannot recompute it from the payload, the chain verifier does.
     OR (doc ->> 'correlation_id') IS DISTINCT FROM NEW.correlation_id
     OR (doc ->> 'actor') IS DISTINCT FROM NEW.actor
     OR (doc ->> 'event_type') IS DISTINCT FROM NEW.event_type
     OR (doc ->> 'object_ref') IS DISTINCT FROM NEW.object_ref
     OR (doc ->> 'payload_hash') IS DISTINCT FROM NEW.payload_hash
     OR (doc ->> 'schema_version') IS DISTINCT FROM NEW.schema_version
     OR v_at IS DISTINCT FROM NEW.at THEN
    RAISE EXCEPTION 'signature not verified: the signed document is not this event' USING ERRCODE = 'NS001';
  END IF;
  -- A1680: the label of the signed version. Major 6 (record-event.v6) is signed under 'noema/record-event/v6'; every other version keeps 'noema/record-event/v1'
  -- byte for byte, as 0019 checked it. schema_version is the signed document's own (checked equal above), so the label cannot be chosen apart from what was signed.
  IF NEW.schema_version ~ '^6\.' THEN
    msg := pg_catalog.convert_to('noema/record-event/v6' || pg_catalog.chr(10), 'UTF8') || NEW.signed_jcs;
  ELSE
    msg := pg_catalog.convert_to('noema/record-event/v1' || pg_catalog.chr(10), 'UTF8') || NEW.signed_jcs;
  END IF;
  IF NOT noema_sig.verify('record-event', NEW.written_by, NEW.sig_key_id, msg, NEW.sig_value) THEN
    RAISE EXCEPTION 'signature not verified' USING ERRCODE = 'NS001';
  END IF;
  RETURN NEW;
END $$;
ALTER FUNCTION public.record_event_verify() OWNER TO noema_migrator;
REVOKE ALL ON FUNCTION public.record_event_verify() FROM PUBLIC;
