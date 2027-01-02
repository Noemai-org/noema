# G3 hidden seed: fingerprint and dispatch

Date: 2027-01-01 · Owner: BO1 · Task: SEC-07 (G3) · Status: the fingerprint step is tested (`tools/ci/test_seed_fingerprint.py`); the workflow it feeds is `g3-hidden.yml` on [noema#1941](https://github.com/Noemai-org/noema/pull/1941), not on `main` until the bundle [noema#1975](https://github.com/Noemai-org/noema/pull/1975) and #1941 merge. Not run against the real seed: BO1 never holds it.

## What the fingerprint is
The SHA-256 of the seed's bytes, lowercase hex, with one trailing newline removed. The workflow refuses a seed whose fingerprint is not a line in `status/G3.md` for the chosen kind (`practice` or `final`) marked `unused` (header of `g3-hidden.yml`).

Test vector (SYNTHETIC, not your seed): `abc` gives `ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad`.

## Steps for the Founder
1. Make the seed and keep it in your password manager. Do not paste it into chat, a PR, a log or a file in the repository.
2. Print its fingerprint without showing the seed on screen (pipe it in from your password manager's CLI; never type it on a command line or at a prompt, where it can reach your shell history):
   ```bash
   <your password manager's command that prints the seed> | python3 -I tools/ci/seed_fingerprint.py
   ```
   The command prints one 64-character line and nothing else. An empty seed exits with code 2.
3. Commit that line under "Hidden-run seed fingerprints" in `status/G3.md` as `fingerprint practice <hex> status: unused` (or `final`), as the existing lines are written.
4. In the GitHub Environment `g3-hidden`, set the secret `G3_HIDDEN_SEED` to the seed. The Environment's required reviewer is you. Its protection rules are yours alone to change; no agent changes them.
5. Dispatch `g3-hidden` from `main` only (the job refuses any other ref before your approval is asked), choosing `practice` or `final`. A run uploads one file, `hidden-totals.json`.

## Check
Run the command in step 2 on the abc vector: `printf '%s' abc | python3 -I tools/ci/seed_fingerprint.py` must print the test vector above.

## Not covered
Whether the fingerprint the workflow computes is byte-for-byte this one: the workflow's header says "the SHA-256 of the seed", and BO1 has not read the hidden layer's own code for this note; the workflow's first step (`fingerprint --kind`) is the judge, and it fails before any scenario exists if they differ. The canary (a build with its protections off) is not wired, so a run ends DOES_NOT_COUNT until it is (status/G3-hidden.md on #1941).
