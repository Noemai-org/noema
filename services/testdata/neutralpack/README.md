# Neutral synthetic example pack (A1074, D8)

SYNTHETIC. Fixture data for core and model unit tests that need a generic pack-shaped input without importing a real pack. Opaque names only (items, units, parties, subject_ref, magnitude, unit). No industry nouns, country terms, currency codes or pack ids (INV-14, A1050, A1051). `forbidden_terms.json` is the list a scan test holds the fixture to. Loaders: `services/core/internal/neutralpack` (Go) and `services/model/tests/neutralpack.py` (Python).
