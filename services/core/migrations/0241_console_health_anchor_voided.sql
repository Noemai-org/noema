-- 0241: the console's System health screen reads how many findings of the newest verification result a verified correction voided (UI-08 console health; REC-07; REQ-UI-003, REQ-AUD-003, REQ-AUD-005,
-- REQ-SEC-004; INV-12, INV-25, A1903). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
-- The number is a claim above the highest open claim (0240, noema#2032); the later pull request to merge renumbers (A34, A2304). It needs 0239 (the column anchor_voided) and 0240 (the function beside it).
--
-- One function, for console_read only, of the login's OWN tenant (console_login_tenant(), 0230), taking no tenant: the voided count of the newest stored result. Newest means the largest id, the insertion
-- order, never the stamp (0199, 0240): the same row console_health_verification_t() answers, read in the same transaction by the console. No row when nothing is stored: the console says "No data", never a
-- zero. A voided anchor was read, so it is among the anchors checked; it is no finding (0239). The function is separate from 0240's, which answers exactly the columns its test names and is never edited.
-- SECURITY DEFINER, owned by record_append, the owner of the console's other reads; it is given one more column on the table 0240 already opened to it, under the same tenant-bound policy.
-- console_read itself gains no privilege on any table and EXECUTE on this one function.

GRANT CREATE ON SCHEMA public TO record_append;

GRANT SELECT (anchor_voided) ON public.record_verification_result TO record_append;

CREATE FUNCTION public.console_health_anchor_voided_t() RETURNS TABLE (o_voided integer)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  IF public.console_login_tenant() IS NULL THEN
    RAISE EXCEPTION 'console: this login is not a tenant''s console login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  RETURN QUERY
    SELECT r.anchor_voided FROM public.record_verification_result r WHERE r.tenant_id = public.console_login_tenant() ORDER BY r.id DESC LIMIT 1;
END $$;
ALTER FUNCTION public.console_health_anchor_voided_t() OWNER TO record_append;
REVOKE ALL ON FUNCTION public.console_health_anchor_voided_t() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.console_health_anchor_voided_t() TO console_read;

REVOKE CREATE ON SCHEMA public FROM record_append;
