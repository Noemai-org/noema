// Package managed is the Signer of a managed key service (SEC-24; A2015, A2018; REQ-SEC-005, REQ-AUD-006; SoT §47.4; INV-03, INV-29): the private key never leaves the service, and the core sends it the bytes
// to sign and takes back a signature.
//
// It speaks plain HTTPS from the standard library, with Signature Version 4 written in this package (the pattern of record/anchor/s3.go): there is no provider SDK in the core manifest (SoT §51), and
// no new dependency. The request form is the JSON form of a KMS-style Sign and GetPublicKey call with an Ed25519 key in RAW mode, so the service signs the message as given in pure Ed25519 and every
// existing verifier works unchanged. No provider has been chosen (the Founder chooses); this package has not been run against a real one, and its tests run against a double (platform/signer/keyservicetest).
//
// The rules, each pinned by a test:
//   - One Signer is one provider key, one key version: the key reference is fixed at construction and is the only one the Signer sends. A key ID is never re-pointed.
//   - The public key of that key is pinned; every signature is verified under it before it is returned, so a wrong-key, wrong-message or malformed answer is a failure and never a signature.
//   - Every deadline, retry, backoff, size limit and credential age is a required setting with no default (Settings, LoadSettings). A missing or zero value refuses to build the Signer.
//   - A retry sends the identical bytes under the identical key reference (Ed25519 is deterministic), only for a failure a retry can fix, only within the attempts the setting allows and the caller's deadline.
//   - A message over MaxMessageBytes is refused before it is sent: never split and never hashed (a hash would be another algorithm).
//   - A real tenant uses short-lived credentials only; a long-lived key is for a synthetic tenant (A2015).
//   - A redirect is never followed, so a credential cannot be sent to another host.
//   - No error carries a provider's text, a key reference or a credential; failures are enum values (signer.Failure).
//
// May import: platform/clock, platform/signer. Must never: be imported by the model service, the console or a connector; hold a seed; name a provider.
package managed
