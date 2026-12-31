package httpapi

import "net/http"

// allowOrigin lets the scripts of origin read the response. The caller must
// have checked that the form accepts it.
func allowOrigin(w http.ResponseWriter, origin string) {
	if origin == "" {
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Expose-Headers", "Location, Retry-After")
}

// allowPreflight tells the browser which requests it can send. The browser
// remembers it for an hour, which saves a request per message.
func allowPreflight(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Methods", "POST")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Max-Age", "3600")
}
