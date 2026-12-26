// Package managedcustody opens the signer of one key version in a managed key service (SEC-24; A2015, A2019; REQ-SEC-005; INV-03, INV-29; SoT §47.4; design note §2.2, §3.1 step 2, D5), the managed
// counterpart of trust/custody's start-up probe. It refuses to start unless, in this order and before any signature is asked for:
//
//  1. the public key is published to the verifiers under the key ID, and is the key pinned in the configuration;
//  2. the service holds that same public key for the one provider key of this version (Pin);
//
// and then it asks for one probe signature, over a body that names a tenant no real tenant has, and checks it through the public-key directory as the live path would. A key that was never published is
// therefore never asked to sign, and a re-pointed key reference, a wrong key, a disabled key or a service that is down stops the process. The probe signature is thrown away.
//
// May import: platform/signer, platform/signer/managed, platform/sigverify. Must never: hold a seed, build a signer for an unpublished key, or fall back to another key.
package managedcustody
