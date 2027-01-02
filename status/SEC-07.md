# SEC-07 · gosec findings of `services/core` (BO1, 31 Dec 2026)

Run: gosec v2.31.0 (A2403), `./...` in `services/core` at the base of this branch, local offline run: **101 issues**, none in a `_test.go` file. The earlier count of 115 came from a run that also covered the five `synthetic/` modules and `benchmark/hostility_proxy`; their findings are NOT listed here.
Ruling of 31 Dec 2026: fix by code change; any suppression is ONE LINE PER FINDING with a written reason, never a blanket file, and is listed in the G3 record for the Founder's sign-off.
STATUS: NOT FIXED. No finding below is fixed or suppressed yet. The disposition column is my first reading, not a decision. Code changes under `services/core` are Tier 1 and meet `core-frozen-diff`; they go in separate small PRs by package.

| rule | severity | file:line | first reading |
|---|---|---|---|
| G101 | HIGH | `cmd/core/compose_notices.go:28` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `cmd/core/confirmations_route.go:76` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `cmd/ops/opslistener/modes.go:62` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `console/settings/settings.go:38` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `console/settings/settings.go:39` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `console/settings/settings.go:41` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `console/settings/settings.go:50` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `console/web/web.go:158` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `evidence/standinsource/standinsource.go:17` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `execution/controller/types.go:92` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/connector_qualification_record_v1_gen.go:89` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/connector_qualification_record_v1_gen.go:90` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/console_action_result_v1_gen.go:63` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/console_mode_change_result_v1_gen.go:122` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/enums_v1_gen.go:441` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/enums_v2_gen.go:589` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/enums_v4_gen.go:39` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/enums_v5_gen.go:39` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/enums_v6_gen.go:39` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/integration_contract_v1_gen.go:182` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/integration_contract_v2_gen.go:261` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/record_event_v4_gen.go:1670` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/record_event_v4_gen.go:1818` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/record_event_v5_gen.go:1665` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/record_event_v5_gen.go:1813` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/record_event_v6_gen.go:1847` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/record_event_v6_gen.go:1849` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `internal/contracts/record_event_v6_gen.go:1997` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `platform/connectorsdk/conformance/types.go:145` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `platform/opsview/opsview.go:64` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G101 | HIGH | `proposalgateway/security.go:35` | probable false positive: a constant NAME matches the credential pattern, no secret value; needs a one-line written reason per finding |
| G104 | LOW | `cmd/brakehelper/main.go:266` | unhandled error: fix |
| G104 | LOW | `cmd/brakehelper/main.go:271` | unhandled error: fix |
| G104 | LOW | `cmd/brakehelper/main.go:276` | unhandled error: fix |
| G104 | LOW | `cmd/brakehelper/main.go:289` | unhandled error: fix |
| G104 | LOW | `cmd/core/compose.go:978` | unhandled error: fix |
| G104 | LOW | `cmd/core/compose.go:985` | unhandled error: fix |
| G104 | LOW | `cmd/core/compose_surfaces.go:172` | unhandled error: fix |
| G104 | LOW | `cmd/memoryrecorder/main.go:206` | unhandled error: fix |
| G104 | LOW | `cmd/memoryrecorder/main.go:217` | unhandled error: fix |
| G104 | LOW | `cmd/memoryrecorder/main.go:230` | unhandled error: fix |
| G104 | LOW | `cmd/policypublisher/main.go:290` | unhandled error: fix |
| G104 | LOW | `cmd/policypublisher/main.go:295` | unhandled error: fix |
| G104 | LOW | `cmd/policypublisher/main.go:308` | unhandled error: fix |
| G115 | HIGH | `cmd/tenantinit/apply.go:88` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `cmd/tenantinit/apply.go:91` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `cmd/tenantinit/main.go:164` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `console/oidc/idptest/idptest.go:308` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `console/oidc/idptest/idptest.go:308` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `console/oidc/idptest/idptest.go:308` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `console/secretfile/read_unix.go:30` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `evidence/reconciler/reconciler.go:378` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `evidence/reconciler/reconciler.go:398` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `execution/connector/qualsig/internal/ring/read_unix.go:32` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `execution/signing/signing.go:238` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `outcome/postremedy/sweep.go:76` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `outcome/postremedy/writer.go:218` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `outcome/postremedy/writer.go:231` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `outcome/store/finding.go:138` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `outcome/store/finding.go:148` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `platform/crypto/crypto.go:171` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `platform/sigverify/keydir/read_unix.go:32` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `trust/decide/basis_builder.go:34` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `trust/decide/input.go:69` | integer conversion: fix with a checked conversion or prove the range |
| G115 | HIGH | `trust/grants/keyfiles/read_unix.go:34` | integer conversion: fix with a checked conversion or prove the range |
| G124 | MEDIUM | `console/web/web.go:258` | cookie attribute: fix |
| G124 | MEDIUM | `edge/authtest/edge.go:171` | cookie attribute: fix |
| G124 | MEDIUM | `edge/authtest/edge.go:172` | cookie attribute: fix |
| G124 | MEDIUM | `edge/authtest/edge.go:173` | cookie attribute: fix |
| G124 | MEDIUM | `edge/authtest/edge.go:209` | cookie attribute: fix |
| G204 | MEDIUM | `internal/testpg/testpg.go:443` | subprocess with variable: reason or fix |
| G204 | MEDIUM | `internal/testpg/testpg.go:450` | subprocess with variable: reason or fix |
| G301 | MEDIUM | `cmd/synthetic-operator-idp/key.go:51` | directory mode: fix |
| G302 | MEDIUM | `cmd/synthetic-operator-idp/key.go:54` | file mode: fix |
| G302 | MEDIUM | `trust/custody/custody.go:140` | file mode: fix |
| G304 | MEDIUM | `adapters/fineract/read/accounts.go:81` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `adapters/native/native.go:197` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `adapters/synthetic_tushe/standin_client.go:101` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `adapters/synthetic_tushe/tushe_log_reader.go:64` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `cmd/modeinit/seeds.go:54` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `cmd/synthetic-idp/main.go:104` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `cmd/synthetic-operator-idp/key.go:107` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `cmd/synthetic-operator-idp/key.go:128` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `cmd/synthetic-operator-idp/main.go:143` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `cmd/tenantinit/owner_unix.go:21` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `console/secretfile/read_unix.go:13` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `edge/agentkeys/list.go:149` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `execution/connector/qualsig/internal/ring/read_unix.go:16` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `execution/signing/signing.go:192` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `internal/packpin/packpin.go:27` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `platform/sigverify/keydir/read_unix.go:16` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `trust/custody/custody.go:167` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G304 | MEDIUM | `trust/grants/keyfiles/read_unix.go:18` | file path from a variable: fix by a rooted open, or reason (operator-supplied path) |
| G306 | MEDIUM | `cmd/grantdrill/main.go:82` | file mode: fix |
| G404 | HIGH | `cmd/grantdrill/drill.go:124` | math/rand in a test or drill helper: reason or crypto/rand |
| G404 | HIGH | `cmd/grantdrill/drill.go:124` | math/rand in a test or drill helper: reason or crypto/rand |
| G404 | HIGH | `internal/testpg/consoleseed/consoleseed.go:173` | math/rand in a test or drill helper: reason or crypto/rand |
| G602 | LOW | `trust/intake/refusal.go:71` | slice bounds: fix |
| G704 | HIGH | `cmd/core/main.go:73` | request to a variable URL: reason (fixed configured target) or fix |
| G704 | HIGH | `platform/connectorsdk/conformance/wire/wire.go:237` | request to a variable URL: reason (fixed configured target) or fix |
| G704 | HIGH | `platform/connectorsdk/conformance/wire/wire.go:246` | request to a variable URL: reason (fixed configured target) or fix |
