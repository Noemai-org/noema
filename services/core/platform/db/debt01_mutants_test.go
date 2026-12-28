package db_test

// SEC-13 (DEBT-01 closure evidence): the pin must fail when the property is false. Each case plants one second way into execution_receipt, or one extra privilege on it or on the key
// table, in a fresh copy of the migrated database and requires debt01Violations to report it. REQ-AUD-006, REQ-EXE-004, INV-04, A2323. The planted objects are SYNTHETIC test objects (AGENT-25).

import (
	"context"
	"strings"
	"testing"
	"time"
)

// A role, and its membership of another role, belong to the whole cluster, not to the copied database that migrated(t) returns. A case that plants one of them would
// leave it standing for every other test on the shared cluster (execution_rw a member of noema_migrator made TestNoRuntimeRoleReachesTheMigrationRoleOrHoldsAPrivilegedAttribute
// fail in CI). So such a case plants it on its own probe role, named in probe, which the pin is told to treat as a runtime power; undo removes it again after the case.
type debt01Mutant struct {
	name  string
	sql   string
	probe string
	undo  string
}

var debt01Mutants = []debt01Mutant{
	{name: "a SECURITY DEFINER procedure inserts a receipt and execution_rw may call it", sql: `
		CREATE PROCEDURE public.second_writer_proc(p_id text) LANGUAGE plpgsql SECURITY DEFINER AS $$ BEGIN INSERT INTO public.execution_receipt (receipt_id) VALUES (p_id); END $$;
		GRANT EXECUTE ON PROCEDURE public.second_writer_proc(text) TO execution_rw`},
	{name: "a BEGIN ATOMIC SQL function inserts a receipt (its source text is empty)", sql: `
		CREATE FUNCTION public.second_writer_atomic(p_id text) RETURNS void LANGUAGE sql SECURITY DEFINER BEGIN ATOMIC INSERT INTO public.execution_receipt (receipt_id) VALUES (p_id); END;
		GRANT EXECUTE ON FUNCTION public.second_writer_atomic(text) TO execution_rw`},
	{name: "a function in another schema inserts with a quoted table name", sql: `
		CREATE SCHEMA second_door;
		CREATE FUNCTION second_door.writer(p_id text) RETURNS void LANGUAGE plpgsql SECURITY DEFINER AS $$ BEGIN INSERT INTO public."execution_receipt" (receipt_id) VALUES (p_id); END $$;
		GRANT USAGE ON SCHEMA second_door TO execution_rw;
		GRANT EXECUTE ON FUNCTION second_door.writer(text) TO execution_rw`},
	{name: "a function builds the insert as dynamic SQL", sql: `
		CREATE FUNCTION public.second_writer_dynamic(p_id text) RETURNS void LANGUAGE plpgsql SECURITY DEFINER AS $$ BEGIN EXECUTE format('INSERT INTO public.%I (receipt_id) VALUES (%L)', 'execution_receipt', p_id); END $$;
		GRANT EXECUTE ON FUNCTION public.second_writer_dynamic(text) TO execution_rw`},
	{name: "a dynamic insert sits behind a comment line and a string holding two dashes", sql: `
		CREATE FUNCTION public.second_writer_commented(p_id text) RETURNS void LANGUAGE plpgsql SECURITY DEFINER AS $$ BEGIN
		-- this comment is not code
		EXECUTE 'x--' || format('INSERT INTO public.%I (receipt_id) VALUES (%L)', 'execution_receipt', p_id); END $$;
		GRANT EXECUTE ON FUNCTION public.second_writer_commented(text) TO execution_rw`},
	{name: "an updatable view over the table takes INSERT for execution_rw", sql: `
		CREATE VIEW public.receipt_door AS SELECT * FROM public.execution_receipt;
		GRANT INSERT ON public.receipt_door TO execution_rw`},
	{name: "a rule on the table redirects its inserts", sql: `
		CREATE RULE receipt_redirect AS ON INSERT TO public.execution_receipt DO ALSO NOTHING`},
	{name: "the verifying trigger is recreated with WHEN (false), still ENABLE ALWAYS", sql: `
		DROP TRIGGER execution_receipt_verify ON public.execution_receipt;
		CREATE TRIGGER execution_receipt_verify BEFORE INSERT ON public.execution_receipt FOR EACH ROW WHEN (false) EXECUTE FUNCTION public.execution_receipt_verify();
		ALTER TABLE public.execution_receipt ENABLE ALWAYS TRIGGER execution_receipt_verify`},
	{name: "the verifying trigger fires for UPDATE only", sql: `
		DROP TRIGGER execution_receipt_verify ON public.execution_receipt;
		CREATE TRIGGER execution_receipt_verify BEFORE UPDATE ON public.execution_receipt FOR EACH ROW EXECUTE FUNCTION public.execution_receipt_verify();
		ALTER TABLE public.execution_receipt ENABLE ALWAYS TRIGGER execution_receipt_verify`},
	{name: "A: the trigger is recreated on a same-named verifier in another schema that returns NEW, still ENABLE ALWAYS", sql: `
		CREATE SCHEMA verifier_door;
		CREATE FUNCTION verifier_door.execution_receipt_verify() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$;
		DROP TRIGGER execution_receipt_verify ON public.execution_receipt;
		CREATE TRIGGER execution_receipt_verify BEFORE INSERT ON public.execution_receipt FOR EACH ROW EXECUTE FUNCTION verifier_door.execution_receipt_verify();
		ALTER TABLE public.execution_receipt ENABLE ALWAYS TRIGGER execution_receipt_verify`},
	{name: "B: a second BEFORE INSERT trigger on the table rewrites the row after the verifier", sql: `
		CREATE FUNCTION public.zz_rewrite() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$;
		CREATE TRIGGER zz_rewrite BEFORE INSERT ON public.execution_receipt FOR EACH ROW EXECUTE FUNCTION public.zz_rewrite()`},
	{name: "E: the verifier is replaced by RETURN NEW with the two required strings left in a comment", sql: `
		CREATE OR REPLACE FUNCTION public.execution_receipt_verify() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		-- noema_sig.verify('receipt', ...) and 'signature not verified' are only words in this comment
		RETURN NEW; END $$`},
	{name: "L: a child table inherits the receipt table and takes INSERT for execution_rw", sql: `
		CREATE TABLE public.receipt_child () INHERITS (public.execution_receipt);
		GRANT INSERT ON public.receipt_child TO execution_rw`},
	{name: "the verifier body is replaced by RETURN NEW", sql: `
		CREATE OR REPLACE FUNCTION public.execution_receipt_verify() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$`},
	{name: "a column-level INSERT grant on the receipt table for execution_rw", sql: `
		GRANT INSERT (receipt_id) ON public.execution_receipt TO execution_rw`},
	{name: "a table-level INSERT grant on the receipt table for execution_rw", sql: `
		GRANT INSERT ON public.execution_receipt TO execution_rw`},
	{name: "INSERT on the receipt table for trust_rw", sql: `
		GRANT INSERT ON public.execution_receipt TO trust_rw`},
	{name: "INSERT on the receipt table for orchestrator_rw", sql: `
		GRANT INSERT ON public.execution_receipt TO orchestrator_rw`},
	{name: "INSERT on the receipt table for PUBLIC", sql: `
		GRANT INSERT ON public.execution_receipt TO PUBLIC`},
	{name: "a runtime power is made a member of noema_migrator without inheriting it but able to SET ROLE", probe: "debt01_probe_member", sql: `
		GRANT noema_migrator TO debt01_probe_member WITH INHERIT FALSE, SET TRUE`, undo: `
		REVOKE noema_migrator FROM debt01_probe_member`},
	{name: "execution_rw may execute key_register", sql: `
		GRANT EXECUTE ON FUNCTION public.key_register(text, integer, bytea) TO execution_rw`},
	{name: "PUBLIC may execute key_revoke", sql: `
		GRANT EXECUTE ON FUNCTION public.key_revoke(text, timestamptz) TO PUBLIC`},
	{name: "trust_rw may write the key table", sql: `
		GRANT INSERT, UPDATE ON public.signing_key TO trust_rw`},
	{name: "a second login may execute receipt_insert", probe: "second_receipt_login", sql: `
		GRANT EXECUTE ON FUNCTION public.receipt_insert(text, text, text, bigint, text, text, text, text, text, timestamptz, jsonb, text, text, bytea, timestamptz) TO second_receipt_login`, undo: `
		REVOKE EXECUTE ON FUNCTION public.receipt_insert(text, text, text, bigint, text, text, text, text, text, timestamptz, jsonb, text, text, bytea, timestamptz) FROM second_receipt_login`},
	{name: "A: a verifier of the same name in another schema, the trigger recreated on it, ENABLE ALWAYS", sql: `
		CREATE SCHEMA other_verifier;
		CREATE FUNCTION other_verifier.execution_receipt_verify() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$;
		DROP TRIGGER execution_receipt_verify ON public.execution_receipt;
		CREATE TRIGGER execution_receipt_verify BEFORE INSERT ON public.execution_receipt FOR EACH ROW EXECUTE FUNCTION other_verifier.execution_receipt_verify();
		ALTER TABLE public.execution_receipt ENABLE ALWAYS TRIGGER execution_receipt_verify`},
	{name: "B: a second BEFORE INSERT trigger that rewrites the row after the verifier ran", sql: `
		CREATE FUNCTION public.zz_rewrite() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN NEW.raw_status := 'x'; RETURN NEW; END $$;
		CREATE TRIGGER zz_rewrite BEFORE INSERT ON public.execution_receipt FOR EACH ROW EXECUTE FUNCTION public.zz_rewrite()`},
	{name: "E: the verifier replaced by RETURN NEW, with the two required phrases in a comment", sql: `
		CREATE OR REPLACE FUNCTION public.execution_receipt_verify() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		-- noema_sig.verify( 'receipt' ... ) and the words: signature not verified
		RETURN NEW; END $$`},
	{name: "L: a child table that inherits the receipt table, with INSERT for execution_rw", sql: `
		CREATE TABLE public.receipt_child () INHERITS (public.execution_receipt);
		GRANT INSERT ON public.receipt_child TO execution_rw`},
	{name: "execution_rw itself is made a member of noema_migrator without inheriting it but able to SET ROLE (undone in cleanup)", sql: `
		GRANT noema_migrator TO execution_rw WITH INHERIT FALSE, SET TRUE`, undo: `
		REVOKE noema_migrator FROM execution_rw`},
}

func TestDebt01EachPlantedSecondPathMakesThePinFail(t *testing.T) {
	for _, m := range debt01Mutants {
		t.Run(m.name, func(t *testing.T) {
			pool := migrated(t)
			var extra []string
			if m.probe != "" {
				if _, err := pool.Exec(ctx(t), `DO $$ BEGIN CREATE ROLE `+m.probe+` NOLOGIN; EXCEPTION WHEN duplicate_object THEN NULL; END $$`); err != nil {
					t.Fatalf("the probe role did not create: %v", err)
				}
				extra = []string{m.probe}
			}
			if m.undo != "" {
				// Registered after migrated's own cleanup, so it runs first, while the copied database still exists to take the revoke. A role and its memberships belong to the cluster, so
				// what a case plants there is removed again, and the pin must report nothing once it is (nothing is left standing for another test).
				t.Cleanup(func() {
					c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					defer cancel()
					for _, q := range []string{m.undo, `DROP ROLE IF EXISTS ` + m.probe} {
						if m.probe == "" && strings.HasPrefix(q, "DROP ROLE") {
							continue
						}
						if _, err := pool.Exec(c, q); err != nil {
							t.Errorf("the planted cluster change (%s) was not removed: %v", m.name, err)
						}
					}
					if v := debt01Violations(t, pool, extra...); len(v) != 0 {
						t.Errorf("after the cleanup the pin still reports %v", v)
					}
				})
			}
			if v := debt01Violations(t, pool, extra...); len(v) != 0 {
				t.Fatalf("the unmodified copy already fails the pin, so this case proves nothing: %v", v)
			}
			if _, err := pool.Exec(ctx(t), m.sql); err != nil {
				t.Fatalf("the planted fault did not apply: %v", err)
			}
			if v := debt01Violations(t, pool, extra...); len(v) == 0 {
				t.Fatalf("the pin stays green with this fault planted: %s", m.name)
			}
		})
	}
}
