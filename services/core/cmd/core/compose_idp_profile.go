package main

// compose_idp_profile.go (A2239, A2222, A2242; REQ-SEC-001, AGENT-16, AGENT-25): the environment profile the core runs in. The core reads it for one purpose here: the SYNTHETIC login service's identity stands
// only in the test and bench profiles.

// EnvProfile names the environment profile (the same variable the model service reads). It is not required by the core; only a synthetic identity provider needs it to be exactly "test" or "bench".
const EnvProfile = "NOEMA_PROFILE"
