package requestjson

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeBodyLimit(t *testing.T) {
	const limit = 1 << 20
	for _, size := range []int{limit, limit + 1} {
		body := "{}" + strings.Repeat(" ", size-2)
		req := httptest.NewRequest("POST", "/", strings.NewReader(body))
		if got := Decode(httptest.NewRecorder(), req, &struct{}{}); got != (size == limit) {
			t.Errorf("Decode for %d bytes returned %t", size, got)
		}
	}
}
