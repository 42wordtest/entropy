// Package requestjson decodes bounded, single-value request bodies.
package requestjson

import (
	"encoding/json"
	"io"
	"net/http"
)

// Decode accepts only whitespace after the first value, within the same 1 MiB limit.
func Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	return d.Decode(dst) == nil && d.Decode(new(json.RawMessage)) == io.EOF
}
