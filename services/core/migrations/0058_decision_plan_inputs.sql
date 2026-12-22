-- 0058: the inputs the plan source recomputes a plan from, stored in the decision's own transaction (STM-01; ruling A917, number assigned to C1; PERD REQ-STM-001, REQ-EXE-001, REQ-PLN-002, REQ-DATA-001;
-- SoT INV-03, INV-17, INV-18). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- decision_plan_inputs: one row per ALLOW decision, and one per ESCALATE decision (A1009). `capabilities` are the capability IDs the planner was asked to plan at that evaluation: the authorized capabilities that could run at a first evaluation, or
-- the one capability a continuation step decides (trust/intake PlanRequest.Capabilities). `policy_params` are the parameters of the winning PERMIT rule of each authorised capability, listed or not (capability ID to name to value; A1028: the intake can carry those of an authorised capability that is not runnable at this evaluation, and the table checks the shape of the ID, not which are authorised)
-- and `facts` are the values a continuation learned from verified results (name to value); both are the planner's only sources for a graph `policy_param` and `fact` (A363). Execution reads the row
-- and recomputes the plan from it (A868); a decision with no row is refused by the plan source, never planned from a guess. Trust's login writes the row in the same transaction as the decision; Execution's
-- login only reads it. The row is never updated, deleted or truncated, by any role. `sla_phase` is the SLA phase trust/clocks computed at the decision, one of its four phases (A1009, A918): the queue of an escalation is looked up from the phase of the
-- escalation's disposition, an ESCALATE decision, whose row holds the phase and no plan (no capabilities, no policy params, no facts). The key is the decision (tenant and decision ID), and a trigger (the rule of decision_grant_requires_allow, 0012, and
-- confirmation_spend_requires_allow, 0028) refuses a row for another tenant's decision, for a decision that is neither an ALLOW nor an ESCALATE, for an ALLOW with no capability and for an ESCALATE with a plan. It is a trigger, not a foreign key: a foreign key to decision_record
-- would make TRUNCATE decision_record fail before its no-truncate trigger runs, with a different error code from the one 0012's test pins.

CREATE FUNCTION decision_plan_inputs_shape_ok(capabilities jsonb, policy_params jsonb, facts jsonb) RETURNS boolean
LANGUAGE plpgsql IMMUTABLE SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  cap jsonb;
  seen text[] := ARRAY[]::text[];
  k text;
  v jsonb;
  inner_k text;
  inner_v jsonb;
BEGIN
  IF jsonb_typeof(capabilities) IS DISTINCT FROM 'array' OR jsonb_array_length(capabilities) > 64 THEN
    RETURN false;
  END IF;
  FOR cap IN SELECT * FROM jsonb_array_elements(capabilities) LOOP
    IF jsonb_typeof(cap) IS DISTINCT FROM 'string' OR (cap #>> '{}') !~ '^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$' OR (cap #>> '{}') = ANY (seen) THEN
      RETURN false;
    END IF;
    seen := seen || (cap #>> '{}');
  END LOOP;
  IF jsonb_typeof(policy_params) IS DISTINCT FROM 'object' OR jsonb_typeof(facts) IS DISTINCT FROM 'object' THEN
    RETURN false;
  END IF;
  FOR k, v IN SELECT * FROM jsonb_each(policy_params) LOOP
    IF k !~ '^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$' OR jsonb_typeof(v) IS DISTINCT FROM 'object' THEN
      RETURN false;
    END IF;
    FOR inner_k, inner_v IN SELECT * FROM jsonb_each(v) LOOP
      IF jsonb_typeof(inner_v) IS DISTINCT FROM 'string' THEN
        RETURN false;
      END IF;
    END LOOP;
  END LOOP;
  FOR k, v IN SELECT * FROM jsonb_each(facts) LOOP
    IF jsonb_typeof(v) IS DISTINCT FROM 'string' THEN
      RETURN false;
    END IF;
  END LOOP;
  RETURN true;
END $$;

-- The CHECK below is evaluated by the inserting role, so Trust keeps EXECUTE and no other role, PUBLIC included, holds it (TestNoNonTriggerFunctionInPublicIsExecutableByPublic, the rule of 0015).
REVOKE ALL ON FUNCTION decision_plan_inputs_shape_ok(jsonb, jsonb, jsonb) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION decision_plan_inputs_shape_ok(jsonb, jsonb, jsonb) TO trust_rw;

CREATE TABLE decision_plan_inputs (
  tenant_id        text NOT NULL REFERENCES tenant (tenant_id),
  decision_id      text NOT NULL,
  capabilities     jsonb NOT NULL,
  policy_params    jsonb NOT NULL,
  facts            jsonb NOT NULL,
  sla_phase        text NOT NULL,
  recorded_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT decision_plan_inputs_pkey PRIMARY KEY (tenant_id, decision_id),
  CONSTRAINT decision_plan_inputs_sla_phase CHECK (sla_phase IN ('NOT_STARTED', 'RUNNING', 'AT_RISK', 'BREACHED')),
  CONSTRAINT decision_plan_inputs_shape CHECK (decision_plan_inputs_shape_ok(capabilities, policy_params, facts))
);

-- Only an ALLOW or an ESCALATE decision of the row's own tenant has a row, and only an ALLOW has a plan. The trigger runs as the inserting role, which is Trust and holds SELECT on decision_record, so row security applies to its read.
-- Its search_path is pinned to the catalog with pg_temp LAST and the table is schema-qualified, so a login holding TEMPORARY cannot shadow decision_record with a temporary table holding an ALLOW row.
CREATE FUNCTION decision_plan_inputs_requires_allow() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE decided text; n integer;
BEGIN
  -- A login writes only its own tenant's row. The check comes first so a foreign tenant is refused as a privilege failure (42501), as the row-security policy would, and not as a missing decision.
  IF NEW.tenant_id IS DISTINCT FROM public.decision_login_tenant() THEN
    RAISE EXCEPTION 'decision_plan_inputs: this login may not write for tenant %', NEW.tenant_id USING ERRCODE = 'insufficient_privilege';
  END IF;
  SELECT d.outcome INTO decided FROM public.decision_record d WHERE d.decision_id = NEW.decision_id AND d.tenant_id = NEW.tenant_id;
  IF decided IS DISTINCT FROM 'ALLOW' AND decided IS DISTINCT FROM 'ESCALATE' THEN
    RAISE EXCEPTION 'decision_plan_inputs: decision % of tenant % is not a recorded ALLOW or ESCALATE decision', NEW.decision_id, NEW.tenant_id
      USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  -- The shape CHECK runs after this trigger, so a member that is not of its shape is left to it (the count below is taken only of a list; a NULL is left to NOT NULL).
  n := CASE WHEN jsonb_typeof(NEW.capabilities) = 'array' THEN jsonb_array_length(NEW.capabilities) END;
  IF decided = 'ALLOW' AND n < 1 THEN
    RAISE EXCEPTION 'decision_plan_inputs: the ALLOW decision % holds no capability', NEW.decision_id USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF decided = 'ESCALATE' AND (n IS DISTINCT FROM 0 OR NEW.policy_params IS DISTINCT FROM '{}'::jsonb OR NEW.facts IS DISTINCT FROM '{}'::jsonb) THEN
    RAISE EXCEPTION 'decision_plan_inputs: the ESCALATE decision % holds a phase and no plan', NEW.decision_id USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION decision_plan_inputs_requires_allow() FROM PUBLIC;
CREATE TRIGGER decision_plan_inputs_requires_allow BEFORE INSERT ON decision_plan_inputs FOR EACH ROW EXECUTE FUNCTION decision_plan_inputs_requires_allow();

CREATE TRIGGER decision_plan_inputs_immutable BEFORE UPDATE OR DELETE ON decision_plan_inputs FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER decision_plan_inputs_no_truncate BEFORE TRUNCATE ON decision_plan_inputs FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();

REVOKE ALL ON decision_plan_inputs FROM PUBLIC;
GRANT SELECT, INSERT ON decision_plan_inputs TO trust_rw;   -- only Trust writes the inputs, in the decision's transaction
GRANT SELECT ON decision_plan_inputs TO execution_rw;       -- Execution's plan source reads them

ALTER TABLE decision_plan_inputs ENABLE ROW LEVEL SECURITY;
CREATE POLICY decision_plan_inputs_trust_read ON decision_plan_inputs FOR SELECT TO trust_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY decision_plan_inputs_trust_write ON decision_plan_inputs FOR INSERT TO trust_rw WITH CHECK (tenant_id = decision_login_tenant());
CREATE POLICY decision_plan_inputs_execution_read ON decision_plan_inputs FOR SELECT TO execution_rw USING (tenant_id = decision_login_tenant());
ALTER TABLE decision_plan_inputs FORCE ROW LEVEL SECURITY;
