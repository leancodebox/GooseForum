package middleware

import (
	"net/http"
	"testing"

	"github.com/leancodebox/GooseForum/app/bundles/preferences"
)

func TestSiteMaintenanceDocument(t *testing.T) {
	old := preferences.GetBool("app.maintenance")
	t.Cleanup(func() { preferences.Set("app.maintenance", old) })
	preferences.Set("app.maintenance", true)
	w := requestWithMiddleware(SiteMaintenance, http.MethodGet)
	h := w.Result().Header
	if w.Code != http.StatusServiceUnavailable || w.Body.String() != string(maintenanceHTML) ||
		h.Get("Cache-Control") != "no-store" || h.Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Fatalf("maintenance response: %d %v", w.Code, h)
	}
}
