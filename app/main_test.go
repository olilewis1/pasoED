package main

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestTeacherSignupAndClassSetup(t *testing.T) {
	dataPath := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newApp(store).routes())
	defer srv.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	send := func(req *http.Request) (int, string) {
		t.Helper()
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	get := func(base, path string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, base+path, nil)
		return send(req)
	}
	post := func(path string, form url.Values) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return send(req)
	}
	expect := func(step string, code int, body string, wantCode int, wantText string) {
		t.Helper()
		if code != wantCode || !strings.Contains(body, wantText) {
			t.Fatalf("%s: got %d, want %d containing %q\n%s", step, code, wantCode, wantText, body)
		}
	}

	code, body := get(srv.URL, "/")
	expect("logged-out dashboard redirects to login", code, body, 200, "<h1>Log in</h1>")

	code, body = post("/signup", url.Values{"name": {"Ms Smith"}, "email": {"Smith@School.org"}, "password": {"short"}})
	expect("short password rejected", code, body, 400, "at least 8 characters")

	code, body = post("/signup", url.Values{"name": {"Ms Smith"}, "email": {"Smith@School.org"}, "password": {"password123"}})
	expect("signup lands on create class", code, body, 200, "<h1>Create a class</h1>")

	code, body = post("/signup", url.Values{"name": {"Other"}, "email": {"smith@school.org"}, "password": {"password123"}})
	expect("duplicate email rejected", code, body, 400, "already exists")

	code, body = post("/classes", url.Values{"name": {"7C"}, "year_group": {"7"}})
	expect("non-primary year rejected", code, body, 400, "between Year 1 and Year 6")

	code, body = post("/classes", url.Values{"name": {"1A"}, "year_group": {"1"}})
	expect("KS1 class has no languages", code, body, 200, "Year 1 · KS1 · 10 subjects")

	code, body = post("/classes", url.Values{"name": {"5B"}, "year_group": {"5"}})
	expect("KS2 class has every subject", code, body, 200, "Year 5 · KS2 · 11 subjects")

	csrf, _ := http.NewRequest(http.MethodPost, srv.URL+"/classes", strings.NewReader("name=Evil&year_group=5"))
	csrf.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	csrf.Header.Set("Sec-Fetch-Site", "cross-site")
	if code, _ := send(csrf); code != http.StatusForbidden {
		t.Fatalf("cross-site POST: got %d, want 403", code)
	}

	// Sessions survive a restart: a new server on the same data file still knows the cookie.
	restarted, err := OpenStore(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	srv2 := httptest.NewServer(newApp(restarted).routes())
	defer srv2.Close()
	code, body = get(srv2.URL, "/")
	expect("session survives restart", code, body, 200, "5B")
	if got := len(restarted.ClassesForTeacher(1)); got != 2 {
		t.Fatalf("persisted classes = %d, want 2", got)
	}

	code, body = post("/logout", nil)
	expect("logout", code, body, 200, "<h1>Log in</h1>")

	code, body = post("/login", url.Values{"email": {"smith@school.org"}, "password": {"wrong-password"}})
	expect("wrong password rejected", code, body, 401, "incorrect")

	code, body = post("/login", url.Values{"email": {"smith@school.org"}, "password": {"password123"}})
	expect("login shows classes", code, body, 200, "5B")
}
