package db_test

// SEC-13 (DEBT-01 closure evidence): the pin must fail when the property is false. Each case plants one second way into execution_receipt, or one extra privilege on it or on the key
// table, in a fresh copy of the migrated database and requires debt01Violations to report it. REQ-AUD-006, REQ-EXE-004, INV-04, A2323. The planted objects are SYNTHETIC test objects (AGENT-25).

import "testing"

type debt01Mutant struct {
	name string
	sql  string
}

var debt01Mutants = []debt01Mutant{
	{"a SECURITY DEFINER procedure inserts a receipt and execution_rw may call it", `
		CREATE PROCEDURE public.second_writer_proc(p_id text) LANGUAGE plpgsql SECURITY DEFINER AS $$ BEGIN INSERT INTO public.execution_receipt (receipt_id) VALUES (p_id); END $$;
		GRANT EXECUTE ON PROCEDURE public.second_writer_proc(text) TO execution_rw`},
	{"a BEGIN ATOMIC SQL function inserts a receipt (its source text is empty)", `
		CREATE FUNCTION public.second_writer_atomic(p_id text) RETURNS void LANGUAGE sql SECURITY DEFINER BEGIN ATOMIC INSERT INTO public.execution_receipt (receipt_id) VALUES (p_id); END;
		GRANT EXECUTE ON FUNCTION public.second_writer_atomic(text) TO execution_rw`},
	{"a function in another schema inserts with a quoted table name", `
		CREATE SCHEMA second_door;
		CREATE FUNCTION second_door.writer(p_id text) RETURNS void LANGUAGE plpgsql SECURITY DEFINER AS $$ BEGIN INSERT INTO public."execution_receipt" (receipt_id) VALUES (p_id); END $$;
		GRANT USAGE ON SCHEMA second_door TO execution_rw;
		GRANT EXECUTE ON FUNCTION second_door.writer(text) TO execution_rw`},
	{"a function builds the insert as dynamic SQL", `
		CREATE FUNCTION public.second_writer_dynamic(p_id text) RETURNS void LANGUAGE plpgsql SECURITY DEFINER AS $$ BEGIN EXECUTE format('INSERT INTO public.%I (receipt_id) VALUES (%L)', 'execution_receipt', p_id); END $$;
		GRANT EXECUTE ON FUNCTION public.second_writer_dynamic(text) TO execution_rw`},
	{"a dynamic insert sits behind a comment line and a string holding two dashes", `
		CREATE FUNCTION public.second_writer_commented(p_id text) RETURNS void LANGUAGE plpgsql SECURITY DEFINER AS $$ BEGIN
		-- this comment is not code
		EXECUTE 'x--' || format('INSERT INTO public.%I (receipt_id) VALUES (%L)', 'execution_receipt', p_id); END $$;
		GRANT EXECUTE ON FUNCTION public.second_writer_commented(text) TO execution_rw`},
	{"an updatable view over the table takes INSERT for execution_rw", `
		CREATE VIEW public.receipt_door AS SELECT * FROM public.execution_receipt;
		GRANT INSERT ON public.receipt_door TO execution_rw`},
	{"a rule on the table redirects its inserts", `
		CREATE RULE receipt_redirect AS ON INSERT TO public.execution_receipt DO ALSO NOTHING`},
	{"the verifying trigger is recreated with WHEN (false), still ENABLE ALWAYS", `
		DROP TRIGGER execution_receipt_verify ON public.execution_receipt;
		CREATE TRIGGER execution_receipt_verify BEFORE INSERT ON public.execution_receipt FOR EACH ROW WHEN (false) EXECUTE FUNCTION public.execution_receipt_verify();
		ALTER TABLE public.execution_receipt ENABLE ALWAYS TRIGGER execution_receipt_verify`},
	{"the verifying trigger fires for UPDATE only", `
		DROP TRIGGER execution_receipt_verify ON public.execution_receipt;
		CREATE TRIGGER execution_receipt_verify BEFORE UPDATE ON public.execution_receipt FOR EACH ROW EXECUTE FUNCTION public.execution_receipt_verify();
		ALTER TABLE public.execution_receipt ENABLE ALWAYS TRIGGER execution_receipt_verify`},
	{"the verifier body is replaced by RETURN NEW", `
		CREATE OR REPLACE FUNCTION public.execution_receipt_verify() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$`},
	{"a column-level INSERT grant on the receipt table for execution_rw", `
		GRANT INSERT (receipt_id) ON public.execution_receipt TO execution_rw`},
	{"a table-level INSERT grant on the receipt table for execution_rw", `
		GRANT INSERT ON public.execution_receipt TO execution_rw`},
	{"INSERT on the receipt table for trust_rw", `
		GRANT INSERT ON public.execution_receipt TO trust_rw`},
	{"INSERT on the receipt table for orchestrator_rw", `
		GRANT INSERT ON public.execution_receipt TO orchestrator_rw`},
	{"INSERT on the receipt table for PUBLIC", `
		GRANT INSERT ON public.execution_receipt TO PUBLIC`},
	{"execution_rw is made a member of noema_migrator without inheriting it but able to SET ROLE", `
		GRANT noema_migrator TO execution_rw WITH INHERIT FALSE, SET TRUE`},
	{"execution_rw may execute key_register", `
		GRANT EXECUTE ON FUNCTION public.key_register(text, integer, bytea) TO execution_rw`},
	{"PUBLIC may execute key_revoke", `
		GRANT EXECUTE ON FUNCTION public.key_revoke(text, timestamptz) TO PUBLIC`},
	{"trust_rw may write the key table", `
		GRANT INSERT, UPDATE ON public.signing_key TO trust_rw`},
	{"a second login may execute receipt_insert", `
		DO $$ BEGIN CREATE ROLE second_receipt_login NOLOGIN; EXCEPTION WHEN duplicate_object THEN NULL; END $$;
		GRANT EXECUTE ON FUNCTION public.receipt_insert(text, text, text, bigint, text, text, text, text, text, timestamptz, jsonb, text, text, bytea, timestamptz) TO second_receipt_login`},
}

func TestDebt01EachPlantedSecondPathMakesThePinFail(t *testing.T) {
	for _, m := range debt01Mutants {
		t.Run(m.name, func(t *testing.T) {
			pool := migrated(t)
			if v := debt01Violations(t, pool); len(v) != 0 {
				t.Fatalf("the unmodified copy already fails the pin, so this case proves nothing: %v", v)
			}
			if _, err := pool.Exec(ctx(t), m.sql); err != nil {
				t.Fatalf("the planted fault did not apply: %v", err)
			}
			if v := debt01Violations(t, pool); len(v) == 0 {
				t.Fatalf("the pin stays green with this fault planted: %s", m.name)
			}
		})
	}
}
