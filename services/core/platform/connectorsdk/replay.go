package connectorsdk

import "net/http"

// NoReplay makes a request not replayable by Go's HTTP transport (INV-07, AGENT-08). The transport resends a request on its own when a reused connection is closed after the request was sent, if
// the request has no body or a GetBody and is idempotent by method or carries an Idempotency-Key header. A write that is lost after the commit would then be sent twice for one apply, which is
// a retry that needs a new grant, and on a target that does not deduplicate by key it is two effects. A connector calls NoReplay on every write request before it sends it; a request with a
// body keeps the body and every header. A connector that sets no Idempotency-Key header is not affected, but calling it does no harm.
func NoReplay(req *http.Request) {
	req.GetBody = nil
}
