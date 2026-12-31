-- 0230_record_verification_result_id.sql (REC-07; REQ-AUD-007, REQ-AUD-005, REQ-SEC-004, REQ-DATA-001; INV-11, INV-21; Tier 1: migration; rulings A2238, A2389).
-- Forward-only: 0199 and 0228 are never edited (AGENTS section 7); this one fixes what the independent read of 0199 found (noema#1793). The number is a claim, not a reservation: it is the next
-- one above main's highest when this was written, and the later pull request to merge renumbers (A2383, A2237).
--
-- The finding. record_verification_result.id is GENERATED ALWAYS AS IDENTITY, which stops an ordinary insert from naming an id. It does not stop `INSERT ... OVERRIDING SYSTEM VALUE`, which any
-- role that holds INSERT may use, and the result writer (record_verify_result, 0228) holds INSERT. record/anchorstatus reads "the newest result" as `ORDER BY id DESC LIMIT 1`, so a result
-- written with a very high id would be read as the newest for ever and every later run would be hidden behind it, and the identity sequence would later collide with it. A writer is the sole
-- source of the content of a result, so the content is not the new power; the new power is the order, which belongs to the database.
--
-- What it does. A BEFORE INSERT trigger replaces whatever id the statement carried with the identity sequence's next value. The id is therefore the database's in every case: it is the order in
-- which the rows were written, whoever wrote them and however. The trigger is ENABLE ALWAYS, so a session that sets session_replication_role to replica does not skip it. The function is
-- SECURITY DEFINER with a pinned search_path, owned by the table's owner, which holds the sequence: the writer gets no privilege on the sequence and no EXECUTE (the writer role stays INSERT-only
-- on the one table, 0228). The identity default has already taken one value of the sequence when the trigger runs, so each row now takes two and the stored ids are monotone with gaps; nothing
-- reads an id except to order by it. No stored row is touched.

CREATE FUNCTION public.record_verification_result_set_id() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  NEW.id := pg_catalog.nextval(pg_catalog.pg_get_serial_sequence('public.record_verification_result', 'id'));
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.record_verification_result_set_id() FROM PUBLIC;

CREATE TRIGGER record_verification_result_set_id BEFORE INSERT ON public.record_verification_result FOR EACH ROW EXECUTE FUNCTION public.record_verification_result_set_id();
ALTER TABLE public.record_verification_result ENABLE ALWAYS TRIGGER record_verification_result_set_id;
