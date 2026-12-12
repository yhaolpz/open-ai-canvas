package handler

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStudioAccessIsPrivateAndUsesRealOwner(t *testing.T) {
	_, svc, _, _ := newDiscoverHandlerTestRouter(t)
	key := strings.Repeat("k", 64)
	if _, err := StudioAccess(svc, "0.0.0.0:8080", "studio", key); err == nil {
		t.Fatal("accepted public listener")
	}
	if _, err := StudioAccess(svc, "127.0.0.1:8080", "studio", ""); err == nil {
		t.Fatal("missing key")
	}
	access, err := StudioAccess(svc, "127.0.0.1:8080", "studio", key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.StudioSession("someone-else"); err == nil {
		t.Fatal("adopted unrelated user")
	}
	r := gin.New()
	group := r.Group("/api", access)
	RegisterAuthRoutes(group, svc)
	RegisterAdminSystemPerformanceRoutes(group, svc)
	t.Setenv("AHAB_COMFYUI_URL", "")
	for _, c := range []struct {
		path, proof, ip, site string
		status                int
	}{
		{"auth/session", key, "127.0.0.1", "same-origin", 200},
		{"auth/profile", key, "127.0.0.1", "same-origin", 200},
		{"admin/studio-models", key, "127.0.0.1", "", 200},
		{"auth/session", "", "127.0.0.1", "same-origin", 403},
		{"auth/session", key, "192.0.2.1", "same-origin", 403},
		{"auth/session", key, "127.0.0.1", "cross-site", 403},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/"+c.path, nil)
		req.RemoteAddr = c.ip + ":12345"
		req.Header.Set("X-Ahab-Studio-Key", c.proof)
		req.Header.Set("Sec-Fetch-Site", c.site)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != c.status || w.Header().Get("Set-Cookie") != "" || strings.Contains(w.Body.String(), key) {
			t.Fatalf("%s: %d", c.path, w.Code)
		}
		if c.status == 200 && strings.HasPrefix(c.path, "auth") && !strings.Contains(w.Body.String(), `"studioOwner":true`) {
			t.Error("missing owner view", c.path)
		}
	}
}
