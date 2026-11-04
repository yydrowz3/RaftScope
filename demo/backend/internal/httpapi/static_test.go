package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestStaticRoutesAndReservedPaths(t *testing.T) {
	files := fstest.MapFS{
		"index.html":    {Data: []byte("<html>console</html>")},
		"assets/app.js": {Data: []byte("console.log('asset')")},
		"api/missing":   {Data: []byte("must not be exposed")},
		"healthz":       {Data: []byte("must not replace health")},
	}
	static, err := StaticHandler(files)
	if err != nil {
		t.Fatal(err)
	}
	s := NewHandler(Options{Static: static})
	defer s.Close()
	for _, tc := range []struct {
		method, path string
		status       int
		body         string
	}{
		{"GET", "/", 200, "<html>console</html>"},
		{"GET", "/about", 200, "<html>console</html>"},
		{"GET", "/nested/client/route", 200, "<html>console</html>"},
		{"HEAD", "/about", 200, ""},
		{"GET", "/assets/app.js", 200, "console.log('asset')"},
		{"HEAD", "/assets/app.js", 200, ""},
		{"GET", "/assets/missing.js", 404, "404 page not found\n"},
		{"GET", "/assets/missing", 404, "404 page not found\n"},
		{"GET", "/assets/", 404, "404 page not found\n"},
		{"GET", "/missing.css", 404, "404 page not found\n"},
		{"GET", "/api/missing", 404, "404 page not found\n"},
		{"GET", "/api", 404, "404 page not found\n"},
		{"GET", "/healthz/extra", 404, "404 page not found\n"},
		{"GET", "/healthz", 200, "{\"status\":\"ok\"}\n"},
		{"POST", "/about", 405, ""},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			s.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || w.Body.String() != tc.body {
				t.Fatalf("status=%d body=%q", w.Code, w.Body.String())
			}
			if strings.HasSuffix(tc.path, ".js") && tc.status == 200 && !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
				t.Fatal(w.Header())
			}
		})
	}
}

func TestStaticRequiresBuiltIndex(t *testing.T) {
	if _, err := StaticHandler(fstest.MapFS{}); err == nil {
		t.Fatal("missing frontend build accepted")
	}
	// Development mode still serves API/health without a frontend build.
	s := NewHandler()
	defer s.Close()
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/about", nil))
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
}
