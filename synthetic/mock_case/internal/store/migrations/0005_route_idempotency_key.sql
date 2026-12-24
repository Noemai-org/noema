-- mock-case schema, v5 (A1316). SYNTHETIC. Forward-only; 0001 to 0004 are not edited.
--
-- A keyed route. Routing a case is an update to a case that already exists, so the case holds the key of its create and a route could not be found by its own key. A route now carries an
-- Idempotency-Key like the create does: the case remembers the key of its latest route and the hash of that route's request, so the same key with the same request is one route (a replay
-- answers with the case as it stands and routes nothing twice), and the same key with another request is a collision. A key is never both a create key and a route key.
-- The column list of cases_guard (0002) names the immutable columns; these two are not among them, and they are granted below.
ALTER TABLE cases ADD COLUMN route_idempotency_key text NOT NULL DEFAULT '';
ALTER TABLE cases ADD COLUMN route_request_hash text NOT NULL DEFAULT '';
ALTER TABLE cases ADD CONSTRAINT cases_route_key_not_create_key CHECK (route_idempotency_key <> idempotency_key);
CREATE UNIQUE INDEX cases_tenant_route_key_uq ON cases (tenant_id, route_idempotency_key) WHERE route_idempotency_key <> '';
GRANT UPDATE (route_idempotency_key, route_request_hash) ON cases TO mock_case_app;
