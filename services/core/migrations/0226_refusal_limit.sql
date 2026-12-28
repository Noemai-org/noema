-- 0226: the limit of the refusals of one principal that have an event of their own (TRU-14; A2156, Interim; REQ-TRU-001, REQ-TRU-002, REQ-AUD-001, REQ-SEC-004; INV-12; AGENT-16). Forward-only: never edited after
-- merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). `Migrate` accepts the gap below this number.
--
-- A refusal at T1 with no admitted intent is one TRUST_REFUSED event. The enterprise may set, for its tenant, how many such events one principal has in one period; one summary event counts the rest. There is no
-- default: with no setting, or with one of the two values missing, every refusal has its own event.
--
-- refusal_limit_setting: one row for each version of the tenant's setting. Insert-only: a change is the next version, and both values NULL is "no limit". It is written by the tenant's admin emitter login (0042)
-- through refusal_limit_set_t(); the tenant and the login are the database's, never arguments (INV-12). The time is the caller's: each of the three functions takes the process's clock as its last argument, and none reads
-- the database's, so the same calls at the same given times give the same answers on any day, and a test or a replay sets the clock and rewrites no row (INV-21; C1 and SR on noema#1846).
--
-- refusal_window: the open period of one principal: when it started and how many refusals it holds, and nothing else (no reference, no hash, no text). The period starts with a refusal, not with the clock. The limit
-- and the period of a window are those of the setting in force when it started, so a window ends at the end of its period or when the setting changes, whichever is first. The count over the limit is what
-- the summary says. A window is deleted in the transaction that appends its summary, so a refusal has an event of its own or a place in one summary, never both and never neither.
--
-- Trust holds no privilege on either table. Its two functions run as record_append, for the tenant of the login, and take one advisory lock for each tenant before anything is read, so two refusals at the limit are
-- counted one after the other. The lock is taken before the Record's chain head by every caller, so the two cannot deadlock.

CREATE TABLE public.refusal_limit_setting (
  tenant_id      text        NOT NULL REFERENCES public.tenant (tenant_id),
  config_version bigint      NOT NULL CHECK (config_version >= 1),
  max_refusals   integer     CHECK (max_refusals >= 1),     -- NULL: not set
  window_seconds integer     CHECK (window_seconds >= 1),   -- NULL: not set
  set_by         text        NOT NULL CHECK (set_by <> ''), -- the login that set it (session_user), never a caller's word
  set_at         timestamptz NOT NULL,
  -- the primary key is the one index of the one query path (the versions of a tenant, newest first)
  CONSTRAINT refusal_limit_setting_pkey PRIMARY KEY (tenant_id, config_version)
);

CREATE TABLE public.refusal_window (
  tenant_id     text        NOT NULL REFERENCES public.tenant (tenant_id),
  principal_id  text        NOT NULL CHECK (principal_id ~ '^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$'),   -- the one principal id format (platform/principalid, migration 0119)
  window_start  timestamptz NOT NULL,
  refused_count bigint      NOT NULL CHECK (refused_count >= 1),
  -- the primary key is the index of the count: one open window for each principal
  CONSTRAINT refusal_window_pkey PRIMARY KEY (tenant_id, principal_id)
);
CREATE INDEX refusal_window_start_idx ON public.refusal_window (tenant_id, window_start);   -- the sweep: a tenant's windows, oldest first

CREATE TRIGGER refusal_limit_setting_immutable BEFORE UPDATE OR DELETE ON public.refusal_limit_setting FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER refusal_limit_setting_no_truncate BEFORE TRUNCATE ON public.refusal_limit_setting FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER refusal_window_no_truncate BEFORE TRUNCATE ON public.refusal_window FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();

REVOKE ALL ON public.refusal_limit_setting FROM PUBLIC;
REVOKE ALL ON public.refusal_window FROM PUBLIC;
GRANT SELECT, INSERT ON public.refusal_limit_setting TO record_append;   -- the owner of the functions below; the policies admit it for one tenant's login only
GRANT SELECT, INSERT, UPDATE, DELETE ON public.refusal_window TO record_append;

ALTER TABLE public.refusal_limit_setting ENABLE ROW LEVEL SECURITY;
CREATE POLICY refusal_limit_setting_control_plane_read ON public.refusal_limit_setting FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY refusal_limit_setting_control_plane_write ON public.refusal_limit_setting FOR INSERT TO record_append WITH CHECK (tenant_id = public.admin_login_tenant());
CREATE POLICY refusal_limit_setting_trust_read ON public.refusal_limit_setting FOR SELECT TO record_append USING (tenant_id = public.decision_login_tenant());
ALTER TABLE public.refusal_limit_setting FORCE ROW LEVEL SECURITY;

ALTER TABLE public.refusal_window ENABLE ROW LEVEL SECURITY;
CREATE POLICY refusal_window_trust ON public.refusal_window FOR ALL TO record_append USING (tenant_id = public.decision_login_tenant()) WITH CHECK (tenant_id = public.decision_login_tenant());
CREATE POLICY refusal_window_control_plane_read ON public.refusal_window FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());   -- refusal_limit_set_t dates a setting after every open window
ALTER TABLE public.refusal_window FORCE ROW LEVEL SECURITY;

GRANT CREATE ON SCHEMA public TO record_append;

-- The one way to set the limit: the next version, for the login's own tenant. Either value may be NULL. It takes the tenant's lock, so no refusal is counted while it runs, and it is dated after the versions before it
-- and after every open window, whatever the clock does, so "the setting in force when the window started" has one answer. Returns the version.
CREATE FUNCTION public.refusal_limit_set_t(p_max_refusals integer, p_window_seconds integer, p_now timestamptz) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant(); v_version bigint; v_last timestamptz;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'refusal limit: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_now IS NULL THEN
    RAISE EXCEPTION 'refusal limit: the time is needed' USING ERRCODE = 'null_value_not_allowed';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('refusal-limit:' || v_tenant, 0));
  SELECT COALESCE(max(s.config_version), 0) + 1, max(s.set_at) INTO v_version, v_last FROM public.refusal_limit_setting s WHERE s.tenant_id = v_tenant;
  SELECT GREATEST(v_last, max(w.window_start)) INTO v_last FROM public.refusal_window w WHERE w.tenant_id = v_tenant;
  INSERT INTO public.refusal_limit_setting (tenant_id, config_version, max_refusals, window_seconds, set_by, set_at)
  VALUES (v_tenant, v_version, p_max_refusals, p_window_seconds, session_user::text, GREATEST(p_now, v_last + interval '1 microsecond'));
  RETURN v_version;
END $$;
ALTER FUNCTION public.refusal_limit_set_t(integer, integer, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.refusal_limit_set_t(integer, integer, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.refusal_limit_set_t(integer, integer, timestamptz) TO record_emitter;

-- The limit and the end of a window that started at p_start: internal, no login may call it. A window is made only under a setting that has both values, and a setting is never changed or deleted; should one be
-- missing, this refuses (fail closed), or the window would have no end and stay open without a word.
CREATE FUNCTION public.refusal_window_bounds(p_tenant text, p_start timestamptz, OUT o_max integer, OUT o_end timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  SELECT s.max_refusals, p_start + make_interval(secs => s.window_seconds) INTO o_max, o_end
    FROM public.refusal_limit_setting s WHERE s.tenant_id = p_tenant AND s.set_at <= p_start ORDER BY s.config_version DESC LIMIT 1;
  IF o_max IS NULL OR o_end IS NULL THEN
    RAISE EXCEPTION 'refusal window: no setting was in force when it started' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT LEAST(o_end, min(n.set_at)) INTO o_end FROM public.refusal_limit_setting n WHERE n.tenant_id = p_tenant AND n.set_at > p_start;
END $$;
ALTER FUNCTION public.refusal_window_bounds(text, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.refusal_window_bounds(text, timestamptz) FROM PUBLIC;

-- Counts one refusal of a principal of the login's tenant, and says what the caller appends in this same transaction:
--   o_known: the event of this refusal is on the tenant's Record already (the same request again); nothing is counted.
--   o_write: the refusal has an event of its own; when it is false the refusal is counted for the summary.
--   o_rest:  when it is not NULL, a window ended and held this many refusals with no event; the caller appends their summary, from o_from to o_to. The window is gone with it.
CREATE FUNCTION public.refusal_count_t(p_principal text, p_event_id text, p_now timestamptz)
RETURNS TABLE (o_known boolean, o_write boolean, o_rest bigint, o_from timestamptz, o_to timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  v_tenant text := public.decision_login_tenant();
  v_now    timestamptz;
  v_window public.refusal_window%ROWTYPE;
  v_set    public.refusal_limit_setting%ROWTYPE;
  v_max    integer;
  v_end    timestamptz;
  v_found  boolean;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'refusal count: this login is not a tenant''s Trust login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_principal IS NULL OR p_event_id IS NULL OR p_now IS NULL THEN
    RAISE EXCEPTION 'refusal count: the principal, the event and the time are needed' USING ERRCODE = 'null_value_not_allowed';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('refusal-limit:' || v_tenant, 0));
  IF EXISTS (SELECT 1 FROM public.record_event e WHERE e.tenant_id = v_tenant AND e.event_id = p_event_id) THEN
    RETURN QUERY SELECT true, false, NULL::bigint, NULL::timestamptz, NULL::timestamptz;
    RETURN;
  END IF;
  o_known := false;
  v_now := p_now;
  SELECT * INTO v_window FROM public.refusal_window w WHERE w.tenant_id = v_tenant AND w.principal_id = p_principal;
  v_found := FOUND;
  IF v_found THEN
    SELECT b.o_max, b.o_end INTO v_max, v_end FROM public.refusal_window_bounds(v_tenant, v_window.window_start) b;
    IF v_now >= v_end THEN
      DELETE FROM public.refusal_window w WHERE w.tenant_id = v_tenant AND w.principal_id = p_principal;
      IF v_window.refused_count > v_max THEN
        o_rest := v_window.refused_count - v_max; o_from := v_window.window_start; o_to := v_end;
      END IF;
      v_found := false;
    END IF;
  END IF;
  IF v_found THEN
    UPDATE public.refusal_window w SET refused_count = w.refused_count + 1 WHERE w.tenant_id = v_tenant AND w.principal_id = p_principal;
    o_write := v_window.refused_count < v_max;
    RETURN NEXT;
    RETURN;
  END IF;
  o_write := true;   -- the first refusal of a window, or no limit: a limit is at least one
  SELECT * INTO v_set FROM public.refusal_limit_setting s WHERE s.tenant_id = v_tenant ORDER BY s.config_version DESC LIMIT 1;
  IF v_set.max_refusals IS NOT NULL AND v_set.window_seconds IS NOT NULL THEN
    INSERT INTO public.refusal_window (tenant_id, principal_id, window_start, refused_count) VALUES (v_tenant, p_principal, GREATEST(v_now, v_set.set_at), 1);
  END IF;
  RETURN NEXT;
END $$;
ALTER FUNCTION public.refusal_count_t(text, text, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.refusal_count_t(text, text, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.refusal_count_t(text, text, timestamptz) TO trust_rw;

-- Closes the oldest window of the login's tenant that has ended, for the sweep. No row: none has ended. o_rest is how many of its refusals have no event; when it is above zero the caller appends their summary in this
-- same transaction, and when it is zero there is nothing to append.
CREATE FUNCTION public.refusal_window_close_t(p_now timestamptz)
RETURNS TABLE (o_principal text, o_rest bigint, o_from timestamptz, o_to timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.decision_login_tenant(); v_now timestamptz := p_now;
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'refusal window: this login is not a tenant''s Trust login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_now IS NULL THEN
    RAISE EXCEPTION 'refusal window: the time is needed' USING ERRCODE = 'null_value_not_allowed';
  END IF;
  PERFORM pg_advisory_xact_lock(hashtextextended('refusal-limit:' || v_tenant, 0));
  SELECT w.principal_id, GREATEST(w.refused_count - b.o_max, 0), w.window_start, b.o_end INTO o_principal, o_rest, o_from, o_to
    FROM public.refusal_window w CROSS JOIN LATERAL public.refusal_window_bounds(v_tenant, w.window_start) b
   WHERE w.tenant_id = v_tenant AND b.o_end <= v_now ORDER BY w.window_start, w.principal_id LIMIT 1;
  IF NOT FOUND THEN
    RETURN;
  END IF;
  DELETE FROM public.refusal_window w WHERE w.tenant_id = v_tenant AND w.principal_id = o_principal;
  RETURN NEXT;
END $$;
ALTER FUNCTION public.refusal_window_close_t(timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.refusal_window_close_t(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.refusal_window_close_t(timestamptz) TO trust_rw;

REVOKE CREATE ON SCHEMA public FROM record_append;
