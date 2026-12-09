-- IL's load route (A927, A1043). A loaded transfer has no amount. SYNTHETIC. Forward-only.
ALTER TABLE transfers ALTER COLUMN amount_minor DROP NOT NULL;
ALTER TABLE transfers ALTER COLUMN currency DROP NOT NULL;
