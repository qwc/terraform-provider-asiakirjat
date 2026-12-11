package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fake records the last request and answers with a fixed status and body.
func fake(t *testing.T, status int, body string) (*Client, *http.Request) {
	t.Helper()
	last := &http.Request{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*last = *r.Clone(context.Background())
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL+"/docs/", "secret"), last
}

func TestDeleteSendsForceOnlyWhenAsked(t *testing.T) {
	c, last := fake(t, http.StatusNoContent, "")
	ctx := context.Background()

	if err := c.DeleteProject(ctx, 7, false); err != nil {
		t.Fatal(err)
	}
	if last.URL.Path != "/docs/api/manage/projects/7" || last.URL.RawQuery != "" {
		t.Errorf("unforced delete went to %s?%s", last.URL.Path, last.URL.RawQuery)
	}
	if err := c.DeleteProject(ctx, 7, true); err != nil {
		t.Fatal(err)
	}
	if last.URL.RawQuery != "force=true" {
		t.Errorf("force_destroy did not reach the server: query %q", last.URL.RawQuery)
	}
	if err := c.DeleteGroup(ctx, 3, true); err != nil || last.URL.RawQuery != "force=true" {
		t.Errorf("forced group delete: %v, query %q", err, last.URL.RawQuery)
	}
	if got := last.Header.Get("Authorization"); got != "Bearer secret" {
		t.Errorf("Authorization = %q", got)
	}
}

func TestErrorsKeepTheServersMessage(t *testing.T) {
	c, _ := fake(t, http.StatusConflict, `{"error":"the project still holds versions; pass force=true"}`)
	err := c.DeleteProject(context.Background(), 7, false)
	if err == nil || !strings.Contains(err.Error(), "still holds versions") || !strings.Contains(err.Error(), "409") {
		t.Errorf("error = %v", err)
	}
	if IsNotFound(err) {
		t.Error("a 409 counted as not found")
	}

	c, _ = fake(t, http.StatusNotFound, `{"error":"project not found"}`)
	if _, err := c.GetProject(context.Background(), 7); !IsNotFound(err) {
		t.Errorf("a 404 is not reported as not found: %v", err)
	}

	c, _ = fake(t, http.StatusForbidden, `{"error":"Forbidden"}`)
	if _, err := c.GetOrg(context.Background(), 1); err == nil || !strings.Contains(err.Error(), "manage scope") {
		t.Errorf("a 403 does not explain itself: %v", err)
	}
}

func TestLookupReportsAMissAsNotFound(t *testing.T) {
	c, last := fake(t, http.StatusOK, `[]`)
	_, err := c.FindProject(context.Background(), "hand book")
	if !IsNotFound(err) {
		t.Errorf("an empty lookup is not a not-found: %v", err)
	}
	if last.URL.Query().Get("slug") != "hand book" {
		t.Errorf("slug not passed as a query parameter: %q", last.URL.RawQuery)
	}
}
