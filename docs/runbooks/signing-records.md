# Signing the records the Founder signs: exact bytes, sign and verify

Date: 2027-01-01 · Owner: BO1 (prepares; never signs) · Task: SEC-21 (A2010), OD-P-158 · Status: the tool and the bytes are tested against an independent vector (`tools/qualsign/qualsign_test.go`, `test_prepare.py`). Not run with a real key: no operator key exists in this repository or sandbox, and BO1 does not hold one.

## Covers (R23, 2 Jan 2027)
Four kinds, each with its own label, so a signature made for one never verifies as another (tested). `qualsign` refuses any kind not in its table.

| Kind | Label (exact, with its newline) | Body | What it signs |
|---|---|---|---|
| `connector-qualification` | `noema/connector-qualification/v2\n` | JCS of the record without `sig`, with `tenant_id` | a connector qualification record, stored for one tenant (the soak post of [noema#2014](https://github.com/Noemai-org/noema/pull/2014) is this kind) |
| `soak-qualification` | `noema/soak-qualification/v1\n` | JCS of the record without `sig`; no tenant | the result record of a soak run (BEN-36): run id, head SHA, scenario counts, observed target state |
| `model-qualification` | `noema/model-qualification/v1\n` | JCS of the record without `sig`; no tenant | a model qualification record that pins provider and model versions (REL-03, version pinning) |
| `release-attestation` | `noema/release-attestation/v1\n` | JCS of the record without `sig`; no tenant | a release attestation (REL-03): the commit, the image digests and the SBOM digest of one release |

The three new labels are BO1's definition under ruling R23; they are not in the core's `signing` package yet. Whoever verifies these records in the core adds the same label to that package with a test that reads these bytes. The record layouts are the owners' (BEN-36 for the soak, REL-03 for the other two); `prepare.py` signs whatever JSON it is given, minus `sig`.

## The exact bytes (A2010; `signing.QualificationTag`, `qualsig.Canonical`)
```
message = "noema/connector-qualification/v2\n"  ||  body
body    = RFC 8785 (JCS) of the record, WITHOUT its `sig` member, WITH "tenant_id": "<the tenant it is stored for>"
```
The tag is 33 bytes and ends with one newline. The signature is Ed25519 over `message` and is stored as 128 lowercase hex characters (`sig.value`) with the key ID (`sig.key_id`, `qualification.ed25519.<N>`). The tenant is signed but not stored, so the same bytes verify for that tenant only.

## Commands (standard library only; Go `crypto/ed25519`; the key is a file, behind a key-service-shaped `Signer` interface)
```bash
cd tools/qualsign && go build -o /tmp/qualsign . && cd ../..
python3 -I tools/qualsign/prepare.py record.json TENANT [KIND] > body.jcs   # KIND defaults to connector-qualification; the other kinds ignore TENANT (pass an empty string)
/tmp/qualsign bytes -kind KIND -in body.jcs -out message.bin
```
`bytes` prints the message's length and SHA-256. Compare them with the same two numbers from the core's own bytes (`qualsig.Canonical`, then the tag in front) before signing: `prepare.py` works from the JSON as written, and a member the typed record drops or adds would change the body. Do not sign if they differ.

```bash
/tmp/qualsign sign -kind KIND -key /secure/qualification.ed25519.1.key -key-id qualification.ed25519.1 -in body.jcs
/tmp/qualsign pub  -key /secure/qualification.ed25519.1.key -key-id qualification.ed25519.1
/tmp/qualsign verify -kind KIND -pub qualification.ed25519.1.pub -in body.jcs -sig <128 hex>
```
`sign` prints the signature only. The key file holds the 32-byte seed as 64 hex characters, mode 0400 or 0600 (a readable-by-others file is refused). Nothing prints the seed.

## If the operator key does not exist
It does not exist in this repository, and BO1 does not make one. To make one (Founder, offline):
```bash
( umask 077; openssl rand -hex 32 > /secure/qualification.ed25519.1.key )
```
then `qualsign pub` prints the public half to publish as `qualification.ed25519.1.pub` in the directory `NOEMA_QUALIFICATION_PUBLIC_KEY_DIR` names. Key rotation and `archive.jsonl` are in `services/core/execution/connector/qualsig/README.md` (on [noema#1853](https://github.com/Noemai-org/noema/pull/1853)).

## Test vector (SYNTHETIC; RFC 8032 test 1 seed; made by an independent implementation)
seed `9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60`, public `d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a`, body `{"tenant_id":"t"}`, signature `87d5b66fe51bde8b45175ace6268b0f3ed634244c32333d3bc1430efb634be160d266752679a7290d0d9a4b60deb767fca9cc77f564b3a75bef1badab741ca01`. Never use this seed for anything real.

## Not covered
A managed key service implementation of `Signer` (the interface is its shape); the core's own cross-check of `prepare.py` (it lives on the #1853 branch); the soak and REL-03 kinds if they are not qualification records.
