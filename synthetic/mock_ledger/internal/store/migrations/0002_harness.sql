-- A991: the keys of applies that stopped after committing a part. The status read never calls such a key absent.
CREATE TABLE partial_applies (idempotency_key text PRIMARY KEY, created_at timestamptz NOT NULL DEFAULT now());
CREATE TRIGGER partial_applies_immutable BEFORE UPDATE OR DELETE ON partial_applies FOR EACH ROW EXECUTE FUNCTION refuse_change();

-- A994: the IDs of the fresh subjects the harness asks for.
CREATE SEQUENCE subject_seq;
