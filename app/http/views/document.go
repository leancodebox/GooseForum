package views

import (
	"bytes"
	"encoding/json"
	"html/template"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/leancodebox/GooseForum/app/bundles/templateengine"
	"github.com/leancodebox/GooseForum/app/http/httputil"
	"github.com/leancodebox/GooseForum/app/http/page"
	"github.com/leancodebox/GooseForum/app/service/sitebundle"
)

type templateData struct {
	Bundle  *sitebundle.Bundle
	Payload page.Payload
	Lang    string
	output  *bytes.Buffer
}

const payloadScriptOpen = `<script id="goose-payload" type="application/json">`

// WritePayloadJSON appends directly only at the built-in script opening.
// For standalone execution or a different template context, return the value
// to html/template so its contextual escaping still applies.
func (d templateData) WritePayloadJSON() (template.JS, error) {
	if d.output == nil || !bytes.HasSuffix(d.output.Bytes(), []byte(payloadScriptOpen)) {
		return templateengine.EmbeddedJSON(d.Payload)
	}
	if err := json.NewEncoder(d.output).Encode(d.Payload); err != nil {
		return "", err
	}
	// Encode terminates each value with a newline.
	d.output.Truncate(d.output.Len() - 1)
	return "", nil
}

func renderHTML(registry *templateengine.Registry, w http.ResponseWriter, status int, name string, data templateData) error {
	doc := httputil.Document{Status: status}
	if data.Payload.Component == page.ResetPassword {
		doc.Policy = httputil.DocumentSensitive
	}
	return httputil.WriteDocument(w, doc, func(out io.Writer) error {
		data.output, _ = out.(*bytes.Buffer)
		return registry.Execute(out, name, data)
	})
}

// AgreementData is used only by the standalone terms and privacy documents.
type AgreementData struct {
	Site, Title, Body, Lang, Requested string
	BrandType, BrandText, BrandImage   string
	OtherTitle, OtherKind              string
	Theme                              page.ThemePayload
}

// RenderAgreement serves a localized document without the React shell.
func RenderAgreement(c *gin.Context, data AgreementData) {
	doc := httputil.Document{Policy: httputil.DocumentAgreement, Language: data.Lang}
	if err := httputil.WriteDocument(c.Writer, doc, func(w io.Writer) error { return pages.Execute(w, agreementTemplate, data) }); err != nil {
		httputil.DocumentError(c, agreementTemplate, err)
	}
}
