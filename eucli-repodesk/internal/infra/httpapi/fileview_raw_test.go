package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"eucli-repodesk/internal/api"
	fileviewapp "eucli-repodesk/internal/fileview/app"
	fileview "eucli-repodesk/internal/fileview/domain"
	"eucli-repodesk/internal/infra/fsview"
)

type fakeRawResolver struct {
	root string
}

func (r fakeRawResolver) ResolveSpace(_ context.Context, spaceID, _ string) (fileview.SpaceLocation, error) {
	return fileview.SpaceLocation{Root: r.root, RepoID: spaceID}, nil
}

func TestServeRawFileSupportsRangeAndAuth(t *testing.T) {
	root := t.TempDir()
	imgBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 'A', 'B', 'C', 'D', 'E', 'F'}
	if err := os.WriteFile(filepath.Join(root, "logo.png"), imgBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	fv := fileviewapp.New(fileviewapp.Deps{
		Resolver: fakeRawResolver{root: root},
		Disk:     fsview.NewReader(),
	})
	defer fv.Close()

	key := "test-key-raw"
	srv := New(Deps{FileView: fv}, "0.16.0")
	handler, err := srv.Handler(HashKey(key))
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(handler)
	defer ts.Close()

	const spaceID = "0123456789abcdef"

	// 1. Range request returns 206 Partial Content
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/v1/spaces/"+spaceID+"/files/raw?scope=space&path=logo.png", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set(api.VersionHeader, api.APIVersion)
	req.Header.Set("Range", "bytes=8-13")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206, got %d (%s)", resp.StatusCode, string(got))
	}
	if resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("unexpected Content-Type: %q", resp.Header.Get("Content-Type"))
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header")
	}
	if string(got) != "ABCDEF" {
		t.Fatalf("range slice mismatch: got %q want %q", string(got), "ABCDEF")
	}

	// 2. Missing file returns 404
	req404, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/spaces/"+spaceID+"/files/raw?scope=space&path=nope.png", nil)
	req404.Header.Set("Authorization", "Bearer "+key)
	req404.Header.Set(api.VersionHeader, api.APIVersion)
	resp404, err := http.DefaultClient.Do(req404)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp404.Body.Close()
	if resp404.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp404.StatusCode)
	}

	// 3. Unauthorized rejected by guard
	reqUnauth, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/spaces/"+spaceID+"/files/raw?scope=space&path=logo.png", nil)
	respUnauth, err := http.DefaultClient.Do(reqUnauth)
	if err != nil {
		t.Fatal(err)
	}
	_ = respUnauth.Body.Close()
	if respUnauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", respUnauth.StatusCode)
	}
}
