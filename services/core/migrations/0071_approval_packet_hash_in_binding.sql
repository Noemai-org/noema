-- 0071: the approval packet's hash as the ninth bound value of a confirmation (UND-GW1; ruling A1337; REQ-TRU-009, REQ-TRU-015, REQ-TRU-017, REQ-AUD-001; INV-25, INV-34; SoT 38.3 zero gate
-- "an approval that does not match its packet hash", TRU-17 done-when "the packet hash is inside the binding hash"). Forward-only: 0032, 0028 and 0053 are not edited, and no CREATE ROLE here.
--
-- confirmation_request gains `approval_packet_hash`, NULL for a request that has no packet. Its binding check (0032 allowed exactly the eight values) is replaced by one that allows both forms: with no packet
-- hash the canonical form is the eight values byte for byte as 0032 wrote it, so every request already stored and every request made without a packet keeps its binding hash; with one it is the nine values,
-- `approval_packet_hash` first (it sorts before every other key), as trust/confirm.BindingHash writes it. The two checks are the same canonical form as the Go function.
--
-- A request that names a packet hash may be given only that packet: the packet trigger of 0053 is replaced (CREATE OR REPLACE, the same name and the same checks) by one that also refuses a stored packet
-- whose hash is not the request's. The answer trigger of 0053 already records the stored packet's hash on an ACCEPT and refuses an ACCEPT of a request with no stored packet; it is replaced by one that
-- also refuses an ACCEPT of a request that names a packet hash when the stored packet is another one. confirmation_resolution and confirmation_spend (0028) keep the binding hash they were given and compare it
-- with the request's, so they carry the ninth value through the binding hash with no change of their own.

ALTER TABLE confirmation_request ADD COLUMN approval_packet_hash text CHECK (approval_packet_hash IS NULL OR approval_packet_hash ~ '^sha256:[0-9a-f]{64}$');

ALTER TABLE confirmation_request DROP CONSTRAINT confirmation_request_binding_hash_matches;
ALTER TABLE confirmation_request ADD CONSTRAINT confirmation_request_binding_hash_matches CHECK (binding_hash = 'sha256:' || encode(sha256(convert_to(
    CASE WHEN approval_packet_hash IS NULL THEN '{' ELSE '{"approval_packet_hash":"' || approval_packet_hash || '",' END
    || '"capability_id":"' || capability_id || '","evidence_set_hash":"' || evidence_set_hash || '","intent_hash":"' || intent_hash || '","params_hash":"' || params_hash
    || '","plan_hash":"' || plan_hash || '","policy_version":"' || policy_version || '","principal_id":"' || principal_id || '","target_ref":"' || target_ref || '"}', 'UTF8')), 'hex'));

CREATE OR REPLACE FUNCTION approval_packet_agrees_with_request() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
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
  IF req.approval_packet_hash IS NOT NULL AND req.approval_packet_hash IS DISTINCT FROM NEW.packet_hash THEN
    RAISE EXCEPTION 'approval_packet: the packet is not the one its request is bound to' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF jsonb_typeof(doc -> 'expires_at') IS DISTINCT FROM 'string'
     OR doc ->> 'expires_at' !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$' THEN
    RAISE EXCEPTION 'approval_packet: the packet has no valid expires_at' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF (doc ->> 'expires_at')::timestamptz > req.expires_at THEN
    RAISE EXCEPTION 'approval_packet: the packet shows a later deadline than its request' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  RETURN NEW;
END $$;

CREATE OR REPLACE FUNCTION confirmation_answer_requires_packet() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$
DECLARE
  stored text;
  bound text;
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
  SELECT q.approval_packet_hash INTO bound FROM public.confirmation_request q WHERE q.tenant_id = NEW.tenant_id AND q.confirmation_request_id = NEW.confirmation_request_id;
  IF bound IS NOT NULL AND bound IS DISTINCT FROM stored THEN
    RAISE EXCEPTION 'confirmation_answer: the stored packet is not the one the request is bound to' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  IF NEW.packet_hash IS NOT NULL AND NEW.packet_hash IS DISTINCT FROM stored THEN
    RAISE EXCEPTION 'confirmation_answer: the answer names a packet other than the stored one' USING ERRCODE = 'integrity_constraint_violation';
  END IF;
  NEW.packet_hash := stored;
  RETURN NEW;
END $$;
