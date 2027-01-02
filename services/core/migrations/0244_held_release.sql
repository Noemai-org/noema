-- 0244: the once-only release of an overridden hold to a fresh decision of Trust (UI-08; O4 and O9 of docs#485, Interim; A2381; REQ-TRU-017, REQ-TRU-001, REQ-SEC-004, REQ-AUD-001; INV-03, INV-07, INV-11, INV-12,
-- INV-17; AGENT-08, AGENT-16). Forward-only: never edited after merge. No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole).
--
-- PLACEHOLDER NUMBER, the one after 0243 (held_action); the later pull request to merge renumbers (A2304) and `Migrate` accepts a gap.
--
-- held_release: one row when Trust has made the fresh decision that an override asked for. An override is the exact-bound approval of a hold's release condition (O9); it releases nothing by itself, and it
-- is spent once: Trust decides afresh on the whole intent, and this row names that NEW decision and the override's own Record event. A trigger holds the row to the stored override (the decision row of
-- 0243: kind OVERRIDE, that event, that hold), so an event that is not the override's, a refusal, a re-check, a recorded outcome or a hold of another tenant releases nothing, and to a decision that is not the
-- decision that was held (no retry without a new decision and a new grant, AGENT-08). The primary key is the once-only: a second fresh decision on one override is refused by the database. The time is the
-- writer's (no default). Insert-only: no row is edited, deleted or truncated by any role. It issues no grant and dispatches nothing; Trust's own path does, if the fresh decision is an ALLOW.
--
-- Who writes it: Trust's own login (trust_rw), bound to its tenant by row security as held_action is. Who reads it: Trust.

CREATE TABLE public.held_release (
  tenant_id         text        NOT NULL REFERENCES public.tenant (tenant_id),
  hold_ref          text        NOT NULL,
  override_event_id text        NOT NULL,
  decision_id       text        NOT NULL CHECK (decision_id ~ '^dec_[0-9A-Za-z]{2,32}$'),
  released_at       timestamptz NOT NULL,
  CONSTRAINT held_release_pkey PRIMARY KEY (tenant_id, hold_ref),
  CONSTRAINT held_release_decision_key UNIQUE (tenant_id, decision_id),
  CONSTRAINT held_release_hold_fkey FOREIGN KEY (tenant_id, hold_ref) REFERENCES public.held_action (tenant_id, hold_ref),
  CONSTRAINT held_release_override_fkey FOREIGN KEY (tenant_id, override_event_id) REFERENCES public.held_decision (tenant_id, event_id)
);

CREATE FUNCTION public.held_release_bound() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE d public.held_decision; a public.held_action;
BEGIN
  SELECT * INTO d FROM public.held_decision x WHERE x.tenant_id = NEW.tenant_id AND x.event_id = NEW.override_event_id;
  SELECT * INTO a FROM public.held_action y WHERE y.tenant_id = NEW.tenant_id AND y.hold_ref = NEW.hold_ref;
  IF d.hold_ref IS DISTINCT FROM NEW.hold_ref OR d.decision IS DISTINCT FROM 'OVERRIDE' THEN
    RAISE EXCEPTION 'held release: only the override of this hold releases it' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF a.decision_id = NEW.decision_id THEN
    RAISE EXCEPTION 'held release: the fresh decision is a new one, never the decision that was held (AGENT-08)' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.held_release_bound() FROM PUBLIC;

CREATE TRIGGER held_release_bound BEFORE INSERT ON public.held_release FOR EACH ROW EXECUTE FUNCTION public.held_release_bound();
CREATE TRIGGER held_release_immutable BEFORE UPDATE OR DELETE ON public.held_release FOR EACH ROW EXECUTE FUNCTION public.reject_mutation();
CREATE TRIGGER held_release_no_truncate BEFORE TRUNCATE ON public.held_release FOR EACH STATEMENT EXECUTE FUNCTION public.reject_mutation();
ALTER TABLE public.held_release ENABLE ALWAYS TRIGGER held_release_bound;
ALTER TABLE public.held_release ENABLE ALWAYS TRIGGER held_release_immutable;
ALTER TABLE public.held_release ENABLE ALWAYS TRIGGER held_release_no_truncate;

REVOKE ALL ON public.held_release FROM PUBLIC;
GRANT SELECT, INSERT ON public.held_release TO trust_rw;
ALTER TABLE public.held_release ENABLE ROW LEVEL SECURITY;
CREATE POLICY held_release_trust_read ON public.held_release FOR SELECT TO trust_rw USING (tenant_id = public.decision_login_tenant());
CREATE POLICY held_release_trust_write ON public.held_release FOR INSERT TO trust_rw WITH CHECK (tenant_id = public.decision_login_tenant());
ALTER TABLE public.held_release FORCE ROW LEVEL SECURITY;
