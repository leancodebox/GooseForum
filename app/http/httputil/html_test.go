package httputil

import (
	"errors"
	"io"
	"net/http/httptest"
	"testing"
)

func TestWriteHTMLDiscardsFailedRender(t *testing.T) {
	w := httptest.NewRecorder()
	failure := errors.New("render failed")
	err := WriteDocument(w, Document{}, func(out io.Writer) error {
		io.WriteString(out, "discard")
		return failure
	})
	if !errors.Is(err, failure) || w.Body.Len() != 0 || w.Header().Get("Content-Type") != "" {
		t.Fatalf("failed render wrote a response: %v %q", err, w.Body.String())
	}
	err = WriteDocument(w, Document{}, func(out io.Writer) error {
		_, err := io.WriteString(out, "ok")
		return err
	})
	if err != nil || w.Body.String() != "ok" || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("unexpected document: %v %q", err, w.Body.String())
	}
}
