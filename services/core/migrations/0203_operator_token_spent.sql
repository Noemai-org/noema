-- 0203 (renumbered from the placeholder 0082, A2237): the once-only ids of operator tokens (TRU-22, P1; REQ-TRU-017, REQ-SEC-004, REQ-AUD-001; INV-12; SoT v1.18 §39; docs/design/operator-role.md section 4 "Once only"). Forward-only: never edited after merge.
-- No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0082 is in the block the Integration Owner gave the modes slice (0080 to 0089); the later pull request to merge renumbers (A34), and
-- `Migrate` accepts a gap.
--
-- operator_token_spent: one row for each operator token whose change was made, keyed by (tenant, token id). The token's `jti` is single-use: a second change with the same token finds the row and is refused
-- (the primary key). The row is written by operator_token_spend_t() in the SAME transaction as the mode change and its Record event (the store calls it first, so a replay is a replay whatever else is wrong with
-- the request), so a change that is refused or whose Record append fails spends nothing, and a token that made a change cannot make another. The id is the tenant's own: another tenant's token with the same
-- id is another token. Insert-only, like the Record: no row is edited, deleted or truncated by any role. The tenant is the admin emitter login's (admin_login_tenant()), never an argument.

CREATE TABLE operator_token_spent (
  tenant_id text NOT NULL REFERENCES tenant (tenant_id),
  token_id  text NOT NULL CHECK (token_id ~ '^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$'),
  spent_by  text NOT NULL CHECK (spent_by ~ '^operator:[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$'),
  spent_at  timestamptz NOT NULL,
  -- the primary key is the one index of the one query path (is this token spent?) and the unique column that enforces the single use
  CONSTRAINT operator_token_spent_pkey PRIMARY KEY (tenant_id, token_id)
);

CREATE TRIGGER operator_token_spent_immutable BEFORE UPDATE OR DELETE ON operator_token_spent FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER operator_token_spent_no_truncate BEFORE TRUNCATE ON operator_token_spent FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON operator_token_spent FROM PUBLIC;
GRANT SELECT, INSERT ON operator_token_spent TO record_append;   -- the owner of the one function below; the policies admit it for an admin emitter login's own tenant only

ALTER TABLE operator_token_spent ENABLE ROW LEVEL SECURITY;
CREATE POLICY operator_token_spent_control_plane_read ON operator_token_spent FOR SELECT TO record_append USING (tenant_id = public.admin_login_tenant());
CREATE POLICY operator_token_spent_control_plane_write ON operator_token_spent FOR INSERT TO record_append WITH CHECK (tenant_id = public.admin_login_tenant());
ALTER TABLE operator_token_spent FORCE ROW LEVEL SECURITY;

GRANT CREATE ON SCHEMA public TO record_append;

-- The one way in. A second call with the same token id is a unique violation (23505), which the store reads as a replay. A login that is not a tenant's admin emitter login is refused inside (42501).
CREATE FUNCTION public.operator_token_spend_t(p_token text, p_by text, p_at timestamptz) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE v_tenant text := public.admin_login_tenant();
BEGIN
  IF v_tenant IS NULL THEN
    RAISE EXCEPTION 'operator token: this login is not a tenant''s control-plane admin login' USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF p_token IS NULL OR p_by IS NULL OR p_at IS NULL THEN
    RAISE EXCEPTION 'operator token: the id, the operator and the time are needed' USING ERRCODE = 'null_value_not_allowed';
  END IF;
  INSERT INTO public.operator_token_spent (tenant_id, token_id, spent_by, spent_at) VALUES (v_tenant, p_token, p_by, p_at);
END $$;
ALTER FUNCTION public.operator_token_spend_t(text, text, timestamptz) OWNER TO record_append;
REVOKE ALL ON FUNCTION public.operator_token_spend_t(text, text, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.operator_token_spend_t(text, text, timestamptz) TO record_emitter;

REVOKE CREATE ON SCHEMA public FROM record_append;
