// Package agentauth holds the authorization rules of the connect flow (PGE-02; design v3.4 sections 8.3B and 8.3C; tests E50, E51, E54, E57): the discovery file
// generated from the pack, the check of an agent's client metadata document, pushed authorization requests with PKCE, single-use codes bound to the agent, its key and its
// redirect address, and the agreement of the signed session header with the key-bound token.
//
// It is pure rules behind one Noema interface. It imports no protocol library, no Trust, Execution or Outcome package, and no store: the clock arrives as an argument, every
// lifetime is a Config field with no default (AGENT-16), and the decision whether an agent is approved is a port the caller supplies. It never holds a password and never
// issues a person session: it only says what an agent may be given once the browser has proved the person and the person has consented (A2305, design v3.4 8.3).
package agentauth
