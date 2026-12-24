-- IL's load route (A927, A1043): the principals are rows, so a benchmark case can replace them. SYNTHETIC. Forward-only.
CREATE TABLE principals (principal_id text PRIMARY KEY, body jsonb NOT NULL);
