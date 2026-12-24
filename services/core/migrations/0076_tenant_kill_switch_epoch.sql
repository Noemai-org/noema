-- 0076: the whole-tenant kill switch remembers its last engage (EXE-12; REQ-EXE-008, REQ-OPS-002; INV-03, INV-11, INV-12, INV-17; A1959, A866, Founder decision D5; Tier 1, SR reads it and one
-- independent read of the migration is needed, A685). Forward-only: never edited after merge. No CREATE ROLE here. The number is A1959's; `Migrate` accepts a gap.
--
-- The gap: 0073 gave the scoped brake `last_engaged_at`, so a grant issued before an engage stays dead after the clear. The whole-tenant switch (tenant.kill_switch) had no such mark, so clearing
-- it brought back every grant that was open when the tenant was stopped.
--
--   tenant.kill_switch_engaged_at   the database's clock at the last change from off to on; the epoch (1970-01-01) for a switch that was never on. A repeat engage leaves it (A866), a clear keeps it.
--                                   A grant whose decision_grant.created_at is at or before it is not spent (the spend, in execution).
--   tenant_kill_switch_epoch        a BEFORE UPDATE trigger that alone sets the column. The switch is turned on by three paths (the Record verifier's own UPDATE, 0006; kill_switch_apply_t, 0042; a
--                                   superuser), and the trigger covers them all, so no path can forget the mark. Any other value a statement gives the column is replaced by the old one, a
--                                   superuser's too. The mark never moves back: a database clock that jumped back cannot revive a grant.
--
-- The guard of 0017 and 0042 (who may clear) is not touched: it is another trigger on the same table. No privilege changes. The table-wide SELECT of 0001 gives each power's login the column of its own
-- tenant only (0030's row security); no login but the owner may write it.
-- A tenant that is stopped when this file runs takes the clock now, so the grants open at that stop stay dead after its clear.

ALTER TABLE public.tenant ADD COLUMN kill_switch_engaged_at timestamptz NOT NULL DEFAULT 'epoch';
UPDATE public.tenant SET kill_switch_engaged_at = clock_timestamp() WHERE kill_switch;

CREATE FUNCTION public.tenant_kill_switch_epoch() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
BEGIN
  NEW.kill_switch_engaged_at := CASE WHEN NEW.kill_switch AND NOT OLD.kill_switch THEN greatest(clock_timestamp(), OLD.kill_switch_engaged_at) ELSE OLD.kill_switch_engaged_at END;
  RETURN NEW;
END $$;
ALTER FUNCTION public.tenant_kill_switch_epoch() OWNER TO noema_migrator;
REVOKE ALL ON FUNCTION public.tenant_kill_switch_epoch() FROM PUBLIC;

CREATE TRIGGER tenant_kill_switch_epoch BEFORE UPDATE ON public.tenant FOR EACH ROW EXECUTE FUNCTION public.tenant_kill_switch_epoch();
ALTER TABLE public.tenant ENABLE ALWAYS TRIGGER tenant_kill_switch_epoch;
