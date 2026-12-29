-- 0217: whether the Record already says that a stored GOVERNED is held at ASSISTED (EXE-18, A2121 (a); REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; SoT §39 "No silent downgrade"). Forward-only: never edited
-- after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). The later pull request to merge renumbers (A34, A2123).
--
-- A capability set to GOVERNED with nobody to hand over to runs in ASSISTED, and Trust says so on the Record once for each hold (mode-held-payload.v1). The event is the only store of it: its object_ref is the
-- reference of the hold (trust/modes.Held.Ref), so this function finds it through record_event_type_object_idx (0067) and no table repeats what the Record says.
-- Who may ask: a login that writes the Record, for its own tenant, which is the login's and never an argument (INV-12). Only Trust is granted it. It answers yes or no and gives nothing else of the Record.

CREATE FUNCTION public.capability_mode_hold_recorded_t(p_hold_ref text) RETURNS boolean
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.record_login_tenant('write');
BEGIN
  RETURN EXISTS (SELECT 1 FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.event_type = 'OPS_ALERT_RAISED' AND e.object_ref = p_hold_ref AND e.written_by = 'core-trust');
END $$;
GRANT CREATE ON SCHEMA public TO record_append;
ALTER FUNCTION public.capability_mode_hold_recorded_t(text) OWNER TO record_append;
REVOKE CREATE ON SCHEMA public FROM record_append;
REVOKE ALL ON FUNCTION public.capability_mode_hold_recorded_t(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.capability_mode_hold_recorded_t(text) TO trust_rw;
