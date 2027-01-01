-- 0245 (the number is taken at merge, in merge order, A2249 and A2237; it was a placeholder 0105, then 0233, which main's 0233_console_health took): the fixed-size signing form of an execution receipt, checked in the database (SEC-24, ruling A2130; A2016, A2014; REQ-SEC-005, REQ-AUD-006,
-- REQ-EXE-004; INV-04, INV-27; AGENT-15; DEC-2026-11-01 D6, D13). Forward-only: 0013 is not edited.
--
-- A managed key service signs a message of a limited size, and a receipt's contract can exceed it, so execution-receipt.v2 (contracts/schemas) is signed over a fixed-size message: the label
-- `noema/receipt/v1+sha256`, a newline and the SHA-256 of the signed bytes (crypto.DigestSigningMessage's tag form, as sigverify.ReceiptV1Digest). A receipt of major 1 is checked as 0013 checked it; a version that is neither is refused (NS001), where a first draft read it as major 1.
-- execution_receipt_verify (0013) is replaced, under the same name, owner and privileges, by a body that differs in one statement: the message the Ed25519 signature is checked over is chosen from the
-- signed document's own schema_version by noema_sig.receipt_message. The version is the signed document's (it was checked equal to the stored one), so the form cannot be chosen apart from what was signed,
-- and a signature of one form never verifies as the other. Every other check of 0013 is unchanged, statement for statement. The trigger runs on INSERT only, so no stored receipt is read again: every
-- stored receipt keeps the signature it was stored with, and the table is not rewritten. Needs no new extension: sha256(bytea) is in PostgreSQL itself.

CREATE FUNCTION noema_sig.receipt_message(p_schema_version text, p_signed bytea) RETURNS bytea
LANGUAGE plpgsql IMMUTABLE SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  -- the version is read strictly: major 1 is the full form of 0013, major 2 the digest form, and anything else is refused, so that no version that is neither can be read as either (EL on noema#1835)
  IF p_schema_version ~ '^2\.[0-9]+$' THEN
    RETURN pg_catalog.convert_to('noema/receipt/v1+sha256' || pg_catalog.chr(10), 'UTF8') || pg_catalog.sha256(p_signed);
  ELSIF p_schema_version ~ '^1\.[0-9]+$' THEN
    RETURN pg_catalog.convert_to('noema/receipt/v1' || pg_catalog.chr(10), 'UTF8') || p_signed;
  END IF;
  RAISE EXCEPTION 'signature not verified: the receipt schema_version is not major 1 or major 2' USING ERRCODE = 'NS001';
END $$;
ALTER FUNCTION noema_sig.receipt_message(text, bytea) OWNER TO noema_migrator;
REVOKE ALL ON FUNCTION noema_sig.receipt_message(text, bytea) FROM PUBLIC;

CREATE OR REPLACE FUNCTION public.execution_receipt_verify() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE doc jsonb; gs public.grant_spend; msg bytea; want_ack jsonb; v_disp timestamptz;
BEGIN
  IF NEW.signed_jcs IS NULL OR NEW.sig_key_id IS NULL OR NEW.sig_value IS NULL THEN
    RAISE EXCEPTION 'signature not verified: the signed bytes or the signature are missing' USING ERRCODE = 'NS001';
  END IF;
  BEGIN
    doc := pg_catalog.convert_from(NEW.signed_jcs, 'UTF8')::jsonb;
  EXCEPTION WHEN others THEN
    RAISE EXCEPTION 'signature not verified: the signed bytes are not a JSON document' USING ERRCODE = 'NS001';
  END;
  IF jsonb_typeof(doc) <> 'object' OR doc ? 'sig' THEN
    RAISE EXCEPTION 'signature not verified: the signed document must be an object without sig' USING ERRCODE = 'NS001';
  END IF;
  -- The stored document is the signed one plus the signature member, and the signature member is the row's.
  IF NEW.json IS NULL OR (NEW.json - 'sig') IS DISTINCT FROM doc
     OR (NEW.json -> 'sig') IS DISTINCT FROM pg_catalog.jsonb_build_object('key_id', NEW.sig_key_id, 'value', NEW.sig_value) THEN
    RAISE EXCEPTION 'signature not verified: the stored document is not the signed one' USING ERRCODE = 'NS001';
  END IF;
  -- A signed dispatched_at that is not a timestamp is a signature failure, like any other field that disagrees: without this the cast raised 22007 or 22008, which
  -- the Go code does not map to a SECURITY_EVENT (SR's finding 2 on noema#229). Only the cast is inside the handler.
  IF (doc ->> 'dispatched_at') IS NOT NULL THEN
    BEGIN
      v_disp := (doc ->> 'dispatched_at')::timestamptz;
    EXCEPTION WHEN others THEN
      RAISE EXCEPTION 'signature not verified: the signed dispatched_at is not a timestamp' USING ERRCODE = 'NS001';
    END;
  END IF;
  -- D7 check 1: every bound field equals the row's own column. (CASE is computed apart: PL/pgSQL ends an IF condition at the first THEN.)
  IF NEW.external_ack IS NULL THEN want_ack := 'null'::jsonb; ELSE want_ack := pg_catalog.to_jsonb(NEW.external_ack); END IF;
  IF (doc ->> 'receipt_id') IS DISTINCT FROM NEW.receipt_id
     OR (doc ->> 'tenant_id') IS DISTINCT FROM NEW.tenant_id
     OR (doc ->> 'grant_id') IS DISTINCT FROM NEW.grant_id
     OR jsonb_typeof(doc -> 'attempt') IS DISTINCT FROM 'number' OR (doc ->> 'attempt') IS DISTINCT FROM NEW.attempt::text
     OR (doc ->> 'idempotency_key') IS DISTINCT FROM NEW.idempotency_key
     OR (doc ->> 'logical_action') IS DISTINCT FROM NEW.logical_action
     OR (doc ->> 'execution_state') IS DISTINCT FROM NEW.execution_state
     OR (doc ->> 'dispatched_at') IS NULL OR v_disp IS DISTINCT FROM NEW.dispatched_at
     OR (doc -> 'external_ack') IS DISTINCT FROM want_ack
     OR (doc ->> 'transport_result') IS DISTINCT FROM pg_catalog.split_part(NEW.raw_status, ':', 1)
     OR COALESCE(doc ->> 'correlation_id', '') = '' THEN
    RAISE EXCEPTION 'signature not verified: a signed field differs from the row' USING ERRCODE = 'NS001';
  END IF;
  -- D7 check 2: tenant, grant, attempt and idempotency key are the ones E8 recorded in grant_spend.
  SELECT * INTO gs FROM public.grant_spend s WHERE s.grant_id = NEW.grant_id;
  IF NOT FOUND OR gs.tenant_id <> NEW.tenant_id OR gs.attempt <> NEW.attempt OR gs.idempotency_key <> NEW.idempotency_key THEN
    RAISE EXCEPTION 'signature not verified: the receipt does not match the recorded spend' USING ERRCODE = 'NS001';
  END IF;
  -- D7 check 3 and D6: the key is core-execution's, and the signature is over the domain tag followed by the signed bytes.
  -- A2130: the message is chosen by the signed document's own schema_version (the document is the one the row was checked equal to above), by one function.
  msg := noema_sig.receipt_message(doc ->> 'schema_version', NEW.signed_jcs);
  IF NOT noema_sig.verify('receipt', 'core-execution', NEW.sig_key_id, msg, NEW.sig_value) THEN
    RAISE EXCEPTION 'signature not verified' USING ERRCODE = 'NS001';
  END IF;
  RETURN NEW;
END $$;
ALTER FUNCTION public.execution_receipt_verify() OWNER TO noema_migrator;
REVOKE ALL ON FUNCTION public.execution_receipt_verify() FROM PUBLIC;
