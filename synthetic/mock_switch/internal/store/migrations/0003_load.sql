-- IL's load route (A927, A1043). A loaded transfer has no amount, and carries the switch_ref, code and finality the case gives. SYNTHETIC. Forward-only.
ALTER TABLE transfers ALTER COLUMN amount_minor DROP NOT NULL;
ALTER TABLE transfers ALTER COLUMN currency DROP NOT NULL;
ALTER TABLE transfers ADD COLUMN switch_ref text;
-- Given on the loaded event only: a later event derives them from its own status.
ALTER TABLE events ADD COLUMN raw_code text, ADD COLUMN raw_code_label text, ADD COLUMN final boolean;
