-- A927 (noema#1273): the facts the G1 scenario data needs. SYNTHETIC. Forward-only.
-- received_at is when the switch got the transfer; destination_ack is an event field (the destination's acknowledgement as of that event).
ALTER TABLE transfers ADD COLUMN received_at timestamptz NOT NULL DEFAULT '2026-10-01T09:40:00Z';
ALTER TABLE events ADD COLUMN destination_ack boolean NOT NULL DEFAULT false;
