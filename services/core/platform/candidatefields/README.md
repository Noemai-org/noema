# platform/candidatefields

What a candidate is made of, as the pack declares it: `candidate_features` rows, each with the `source_role` of the core's source port that fills it (A1108). The core finds fields by role and holds no field's name.

Tests: `cd services/core && go test ./platform/candidatefields/`
