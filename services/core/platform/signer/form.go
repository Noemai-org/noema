package signer

// The signing form (SEC-24, A2130, A2016; REQ-SEC-005; AGENT-15). A key service signs a message of a limited size; a document whose contract allows more than that is signed, from its new contract
// major on, over a fixed-size message: its label and the SHA-256 digest of its canonical bytes (the "digest form"). Which form a writer uses is decided here, once, by the signer that is ACTIVE:
// a managed signer, or a signer with a configured limit that the full-form message would exceed, takes the digest form; every other signer keeps the form of the version it always wrote. Nothing
// reads a request, a tenant or the document to decide.

// Backended is a Signer that says where its keys live. The managed signer says "managed".
type Backended interface{ Backend() string }

// Limited is a Signer that has a configured message limit in bytes. A limit of zero or less is no limit.
type Limited interface{ MessageLimit() int }

const managedBackend = "managed"

// IsManaged reports whether s keeps its keys in a managed key service. A nil signer, a key-file signer and a signer that names another backend are not.
func IsManaged(s Signer) bool { return HasManagedBackend(s) }

// HasManagedBackend is IsManaged for any value that is composed as a signing port: the receipt and the verdict ports are interfaces of their own, not a Signer, and say where their keys are in the same way.
// A nil value, a value that says nothing and a value that names another backend are not managed.
func HasManagedBackend(v any) bool {
	b, ok := v.(Backended)
	return ok && b.Backend() == managedBackend
}

// DigestFormFor reports whether a writer must use the digest form of a kind: s is managed, or s has a limit and fullMessageLen, the length of the message the full form would sign, is over it.
// With no signer, with a signer that says nothing, and for a negative length, it is false: the full form of the version the writer always wrote.
func DigestFormFor(s Signer, fullMessageLen int) bool {
	if s == nil {
		return false
	}
	if IsManaged(s) {
		return true
	}
	l, ok := s.(Limited)
	return ok && l.MessageLimit() > 0 && fullMessageLen > l.MessageLimit()
}
