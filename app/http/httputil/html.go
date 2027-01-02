package httputil

import (
	"bytes"
	"io"
	"net/http"
	"sync"
)

var htmlBuffers = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// writeHTML commits headers and body only after successful template execution.
// The caller handles errors and must not write a second response after a transport error.
func writeHTML(w http.ResponseWriter, status int, render func(io.Writer) error) error {
	buf := htmlBuffers.Get().(*bytes.Buffer)
	defer func() {
		// Do not retain unusually large documents between requests.
		if buf.Cap() <= 1<<20 {
			buf.Reset()
			htmlBuffers.Put(buf)
		}
	}()
	if err := render(buf); err != nil {
		return err
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	if status != 0 {
		w.WriteHeader(status)
	}
	_, err := buf.WriteTo(w)
	return err
}
