-- 0053: the approval packet stored beside its confirmation request (CON-12 slice 3; PERD REQ-TRU-015, REQ-AUD-001, REQ-SEC-004; SoT 43.2a; INV-11, INV-25). Forward-only: never edited after merge.
-- No CREATE ROLE here (TestNoMigrationAfter0001CreatesARole). Number 0053 is the next free after 0048 and the reservations 0052 (TRU-17, exposure meter) and 0054 (TRU-19, tenant pack set); `Migrate`
-- applies by name and accepts a gap. The later PR to merge renumbers if the order changes (A34).
--
-- approval_packet: what the approver is shown (contracts/schemas/approval-packet.v1.json), assembled by trust/approvalpacket. `packet_json` is the exact text that was hashed (the RFC 8785 form,
-- written by Trust); the database does not canonicalise, it recomputes the SHA-256 of the stored text and refuses any row whose `packet_hash` differs, so the approver is never shown a packet that
-- differs from the one hashed (INV-25). The packet's own bound values must be the request's: its tenant, request id, capability, policy version, intent, parameters, plan and evidence-set hashes
-- (the packet's `hashes.evidence_set_hash` and `eligibility.evidence_set_hash` both), and its `expires_at` may not be later than the request's, so no packet shows a longer deadline than the real one.
-- Compared with the request: tenant, request id, correlation id, capability, policy version, the four hashes and the eligibility copy of the evidence-set hash, and the deadline. Deliberately not
-- compared, because the request holds no such value and Trust alone assembles it: decision_id, the summary, target, reason, parts, risk signals, delegation and the two next-step texts; the amount is
-- bound to the grant's parameters in trust/approvalpacket.Build (A892), never here, since the database cannot recompute the parameters hash. A member that is absent, null or of another type reads
-- as NULL, which is distinct from the request's value, so it is refused.
-- One packet per request (the key). The row is never updated, deleted or truncated, by any role. Trust alone reads and writes it (trust_rw), bound to its login's tenant by row security and by the tenant
-- guard of 0028, as for the three tables of 0032. The only foreign key is to tenant; the request is checked by a trigger that reads it under row security, so a packet never reveals that another
-- tenant's request exists.

CREATE TABLE approval_packet (
  tenant_id               text NOT NULL REFERENCES tenant (tenant_id),
  confirmation_request_id text NOT NULL CHECK (confirmation_request_id ~ '^cfr_[0-9A-Za-z]{2,32}$'),
  packet_hash             text NOT NULL CHECK (packet_hash ~ '^sha256:[0-9a-f]{64}$'),
  packet_json             text NOT NULL,
  recorded_at             timestamptz NOT NULL DEFAULT now(),  -- always the database's now(): set by approval_packet_agrees_with_request()
  CONSTRAINT approval_packet_pkey PRIMARY KEY (tenant_id, confirmation_request_id),
  CONSTRAINT approval_packet_hash_matches CHECK (packet_hash = 'sha256:' || encode(sha256(convert_to(packet_json, 'UTF8')), 'hex'))
);

CREATE TRIGGER approval_packet_immutable BEFORE UPDATE OR DELETE ON approval_packet FOR EACH ROW EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER approval_packet_no_truncate BEFORE TRUNCATE ON approval_packet FOR EACH STATEMENT EXECUTE FUNCTION reject_mutation();
CREATE TRIGGER approval_packet_tenant_guard BEFORE INSERT ON approval_packet FOR EACH ROW EXECUTE FUNCTION confirmation_tenant_guard();

-- The function runs as the inserting role (Trust, which holds SELECT on confirmation_request, so row security applies to its read), with the search_path pinned to the catalog and pg_temp LAST and
-- every table schema-qualified (the rule of 0012, 0028 and 0032).
CREATE FUNCTION approval_packet_agrees_with_request() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  doc jsonb;
  req public.confirmation_request%ROWTYPE;
BEGIN
  NEW.recorded_at := now();
  doc := NEW.packet_json::jsonb;
  IF jsonb_typeof(doc) IS DISTINCT FROM 'object' THEN
    RAISE EXCEPTION 'approval_packet: the packet is not a JSON object' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  SELECT * INTO req FROM public.confirmation_request r WHERE r.tenant_id = NEW.tenant_id AND r.confirmation_request_id = NEW.confirmation_request_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'approval_packet: the request does not exist for this tenant' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF doc ->> 'tenant_id' IS DISTINCT FROM NEW.tenant_id
     OR doc ->> 'confirmation_request_id' IS DISTINCT FROM NEW.confirmation_request_id
     OR doc ->> 'correlation_id' IS DISTINCT FROM req.correlation_id
     OR doc #>> '{action,capability_id}' IS DISTINCT FROM req.capability_id
     OR doc #>> '{policy,policy_version}' IS DISTINCT FROM req.policy_version
     OR doc #>> '{hashes,intent_hash}' IS DISTINCT FROM req.intent_hash
     OR doc #>> '{hashes,params_hash}' IS DISTINCT FROM req.params_hash
     OR doc #>> '{hashes,plan_hash}' IS DISTINCT FROM req.plan_hash
     OR doc #>> '{hashes,evidence_set_hash}' IS DISTINCT FROM req.evidence_set_hash
     OR doc #>> '{eligibility,evidence_set_hash}' IS DISTINCT FROM req.evidence_set_hash THEN
    RAISE EXCEPTION 'approval_packet: the packet disagrees with the values its request is bound to' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  -- the deadline is a signed member and must be there, a string of the contract's Timestamp form (RFC 3339, UTC, Z): a comparison with a missing member is NULL, which would pass
  IF jsonb_typeof(doc -> 'expires_at') IS DISTINCT FROM 'string'
     OR doc ->> 'expires_at' !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$' THEN
    RAISE EXCEPTION 'approval_packet: the packet has no valid expires_at' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF (doc ->> 'expires_at')::timestamptz > req.expires_at THEN
    RAISE EXCEPTION 'approval_packet: the packet shows a later deadline than its request' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER approval_packet_agrees_with_request BEFORE INSERT ON approval_packet FOR EACH ROW EXECUTE FUNCTION approval_packet_agrees_with_request();

REVOKE ALL ON approval_packet FROM PUBLIC;
GRANT SELECT, INSERT ON approval_packet TO trust_rw;   -- only Trust assembles and reads the packet

ALTER TABLE approval_packet ENABLE ROW LEVEL SECURITY;
CREATE POLICY approval_packet_read ON approval_packet FOR SELECT TO trust_rw USING (tenant_id = decision_login_tenant());
CREATE POLICY approval_packet_write ON approval_packet FOR INSERT TO trust_rw WITH CHECK (tenant_id = decision_login_tenant());
ALTER TABLE approval_packet FORCE ROW LEVEL SECURITY;

-- The approver's ACCEPT is the answer to one stored packet (A1012, SR finding P2 4; REQ-TRU-015, INV-25): an ACCEPT of a request that has no stored packet is refused (class 23), and the answer
-- records the hash of the packet that was stored, which the database fills from the one stored packet (a caller that names another hash is refused), so the Record can say which packet the approver
-- saw. A DECLINE needs no packet and names none: refusing is always possible. The trigger name sorts after confirmation_answer_requires_request, so the request is checked first (A1029): an answer to an expired request is 23E01 and to a superseded one 23S01, with or without a packet, and the
-- generic refusal below is for a live request whose packet is missing. The request check also holds the request's advisory lock, so the packet is read under it.
-- The packet is read under the inserting role (Trust) and row security, with the schema-qualified, pinned search_path of the rules above. A replay of an answer (the same request, which the unique key
-- ends) finds its packet still there, since a packet is never deleted.
ALTER TABLE confirmation_answer ADD COLUMN packet_hash text CHECK (packet_hash IS NULL OR packet_hash ~ '^sha256:[0-9a-f]{64}$');
-- NOT VALID: an answer already recorded before this column existed has no hash, and the check binds new rows only
ALTER TABLE confirmation_answer ADD CONSTRAINT confirmation_answer_accept_names_packet CHECK (response <> 'ACCEPT' OR packet_hash IS NOT NULL) NOT VALID;

CREATE FUNCTION confirmation_answer_requires_packet() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE stored text;
BEGIN
  IF NEW.response IS DISTINCT FROM 'ACCEPT' THEN
    IF NEW.packet_hash IS NOT NULL THEN
      RAISE EXCEPTION 'confirmation_answer: only an ACCEPT answers a packet' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NEW;
  END IF;
  SELECT p.packet_hash INTO stored FROM public.approval_packet p WHERE p.tenant_id = NEW.tenant_id AND p.confirmation_request_id = NEW.confirmation_request_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION 'confirmation_answer: the request has no stored packet to accept' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.packet_hash IS NOT NULL AND NEW.packet_hash IS DISTINCT FROM stored THEN
    RAISE EXCEPTION 'confirmation_answer: the answer names a packet other than the stored one' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  NEW.packet_hash := stored;
  RETURN NEW;
END $$;
CREATE TRIGGER confirmation_answer_requires_request_packet BEFORE INSERT ON confirmation_answer FOR EACH ROW EXECUTE FUNCTION confirmation_answer_requires_packet();
