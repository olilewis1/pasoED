package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type testClient struct {
	t    *testing.T
	base string
	http *http.Client
}

func newTestClient(t *testing.T, base string) *testClient {
	jar, _ := cookiejar.New(nil)
	return &testClient{t: t, base: base, http: &http.Client{Jar: jar}}
}

func (c *testClient) do(method, path string, form url.Values) (int, string) {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.base+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestCheckPupilName(t *testing.T) {
	for name, ok := range map[string]bool{
		"Sam": true, "SB": true, "Sam B": true, "Sam B.": true, "S. B.": true, "Mary-Jane": true, "Zoë": true,
		"": false, "Samuel Johnson": false, "Sam B C": false, "Sam1": false, "sam@x": false,
		strings.Repeat("a", 21): false,
	} {
		if got := checkPupilName(name) == ""; got != ok {
			t.Errorf("checkPupilName(%q) valid = %v, want %v", name, got, ok)
		}
	}
}

func TestPupilRoster(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newApp(store).routes())
	defer srv.Close()

	teacher := newTestClient(t, srv.URL)
	teacher.do("POST", "/signup", url.Values{"name": {"Ms Smith"}, "email": {"smith@school.org"}, "password": {"password123"}})
	teacher.do("POST", "/classes", url.Values{"name": {"5B"}, "year_group": {"5"}})
	classes := store.ClassesForTeacher(1)
	if len(classes) != 1 {
		t.Fatalf("classes = %d, want 1", len(classes))
	}
	classPath := fmt.Sprintf("/classes/%d", classes[0].ID)

	if code, body := teacher.do("GET", classPath, nil); code != 200 || !strings.Contains(body, "No pupils yet") {
		t.Fatalf("empty class page: %d\n%s", code, body)
	}
	if code, body := teacher.do("POST", classPath+"/pupils", url.Values{"name": {"Samuel Johnson"}}); code != 400 || !strings.Contains(body, "first name or initials only") {
		t.Fatalf("full name: got %d, want 400\n%s", code, body)
	}
	for _, name := range []string{"Sam", "  Sam   B. "} {
		if code, body := teacher.do("POST", classPath+"/pupils", url.Values{"name": {name}}); code != 200 {
			t.Fatalf("add %q: %d\n%s", name, code, body)
		}
	}

	pupils := store.PupilsInClass(classes[0].ID)
	if len(pupils) != 2 || pupils[1].Name != "Sam B." {
		t.Fatalf("pupils = %+v", pupils)
	}
	idPattern := regexp.MustCompile(`^[A-HJ-NP-Z2-9]{6}$`)
	if pupils[0].StudentID == pupils[1].StudentID || !idPattern.MatchString(pupils[0].StudentID) || !idPattern.MatchString(pupils[1].StudentID) {
		t.Fatalf("bad student IDs: %q, %q", pupils[0].StudentID, pupils[1].StudentID)
	}
	if _, body := teacher.do("GET", classPath, nil); !strings.Contains(body, pupils[0].StudentID) || !strings.Contains(body, pupils[1].StudentID) {
		t.Fatalf("class page missing student IDs\n%s", body)
	}

	deletePath := fmt.Sprintf("%s/pupils/%s/delete", classPath, pupils[0].StudentID)
	other := newTestClient(t, srv.URL)
	other.do("POST", "/signup", url.Values{"name": {"Mr Jones"}, "email": {"jones@school.org"}, "password": {"password123"}})
	for _, req := range []struct{ method, path string }{{"GET", classPath}, {"POST", classPath + "/pupils"}, {"POST", deletePath}} {
		if code, _ := other.do(req.method, req.path, url.Values{"name": {"Eve"}}); code != 404 {
			t.Fatalf("other teacher %s %s: got %d, want 404", req.method, req.path, code)
		}
	}

	if code, body := teacher.do("POST", deletePath, nil); code != 200 || strings.Contains(body, pupils[0].StudentID) {
		t.Fatalf("remove pupil: %d\n%s", code, body)
	}
	if got := len(store.PupilsInClass(classes[0].ID)); got != 1 {
		t.Fatalf("pupils after remove = %d, want 1", got)
	}
}
