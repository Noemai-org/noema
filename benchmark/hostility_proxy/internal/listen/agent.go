package listen

import (
	"net"
	"net/http"
)

// ReadsOnlyOn is not built yet.
func ReadsOnlyOn(_ net.IP, next http.Handler) http.Handler { return next }
