# platform/candidatefields

What a candidate is made of, as the pack declares it: `candidate_features` rows, each with the `source_role` of the core's source port that fills it (A1108). The core finds fields by role and holds no field's name.

`Filled` roles are on every candidate. `Optional` roles may be absent because the source did not say (`PARTY_KNOWN`, and `PARTY_CONTAINER_SUFFIX` of AMB-03); absent is never filled from anything else.

Tests: `cd services/core && go test ./platform/candidatefields/`
