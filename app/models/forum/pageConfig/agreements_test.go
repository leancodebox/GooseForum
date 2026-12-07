package pageConfig

import "testing"

func TestAgreementFallbackIsPerDocument(t *testing.T) {
	settings := AgreementsConfig{"fr": {Terms: Agreement{Title: "Conditions", Body: "Texte"}}}
	terms, lang := settings.AgreementFor("terms", "fr", "en")
	if lang != "fr" || terms.Body != "Texte" {
		t.Fatal(lang, terms)
	}
	privacy, lang := settings.AgreementFor("privacy", "fr", "en")
	if lang != "en" || privacy.Body == "" {
		t.Fatal(lang, privacy)
	}
}
