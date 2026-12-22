-- A927 (noema#1273): the settlement state is a second fact, independent of the credit. SYNTHETIC. Forward-only.
ALTER TABLE events ADD COLUMN settlement_state text NOT NULL DEFAULT 'PENDING';
