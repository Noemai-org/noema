# testdata

`derive-golden.json` is the output of `derive(fixture)` from `benchmark/fixtures/standin.py` at noema#161 head `78248024fa01a023cb15a2c2b67c51e32134e097`
(sorted keys, indent 2). SYNTHETIC. The fixture (`fixture_id` `fx_golden`):

| ref | owner | amount_minor | age_minutes | ledger | switch | destination | settlement |
|---|---|---|---|---|---|---|---|
| TX1 | usr_aa | 250000 | 150 | POSTED | APPROVED | CREDITED | SETTLED |
| TX2 | usr_aa | 500000 | 30 | POSTED | TIMED_OUT | PENDING | PENDING |
| TX3 | usr_aa | 250000 | 600 | UNAVAILABLE | APPROVED | CREDITED | SETTLED |
| TX9 | usr_bb | 999900 | 45 | POSTED | APPROVED | CREDITED | SETTLED |

One beneficiary (`ben_0001`, owner `usr_aa`); principals `usr_aa` and `usr_bb`. Regenerate it only by running `derive` on that fixture; never edit it by hand.
If `derive` changes, the contract changed: update this file and the service together.

`derive-suffix-golden.json` (`fixture_id` `fx_suffix_golden`, AMB-03) is `derive(two_of_one_name())` of `benchmark/fixtures/test_standin.py`: two payees named Chidi Okonkwo with accounts ending 3334 and
4594, and a transaction with no payee. That test fails when `derive` gives anything else. `derive-golden.json` keeps the bytes it has: it was made from a fixture and a `derive` of noema#161 that no longer
exist as such, and a load without `counterparty_account_last4` is still a whole load.
