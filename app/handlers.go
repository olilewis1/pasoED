package main

import (
	"bytes"
	"errors"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"
)

type App struct {
	store *Store
	tmpl  *template.Template
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /signup", a.signupPage)
	mux.HandleFunc("POST /signup", a.signup)
	mux.HandleFunc("GET /login", a.loginPage)
	mux.HandleFunc("POST /login", a.login)
	mux.HandleFunc("POST /logout", a.logout)
	mux.Handle("GET /{$}", a.requireTeacher(a.dashboard))
	mux.Handle("GET /classes/new", a.requireTeacher(a.newClassPage))
	mux.Handle("POST /classes", a.requireTeacher(a.createClass))
	mux.Handle("GET /classes/{id}", a.requireTeacher(a.classPage))
	mux.Handle("POST /classes/{id}/pupils", a.requireTeacher(a.addPupil))
	mux.Handle("POST /classes/{id}/pupils/{studentID}/delete", a.requireTeacher(a.removePupil))
	// Rejects cross-site POSTs (CSRF) using the browser's Sec-Fetch-Site / Origin headers.
	return http.NewCrossOriginProtection().Handler(mux)
}

func (a *App) render(w http.ResponseWriter, status int, name string, data map[string]any) {
	var buf bytes.Buffer
	if err := a.tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		a.serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

func (a *App) serverError(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, "Something went wrong", http.StatusInternalServerError)
}

func (a *App) currentTeacher(r *http.Request) (Teacher, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return Teacher{}, false
	}
	id, ok := a.store.SessionTeacher(c.Value)
	if !ok {
		return Teacher{}, false
	}
	return a.store.TeacherByID(id)
}

func (a *App) requireTeacher(next func(http.ResponseWriter, *http.Request, Teacher)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t, ok := a.currentTeacher(r)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r, t)
	})
}

func (a *App) startSession(w http.ResponseWriter, r *http.Request, teacherID int) error {
	token, err := a.store.CreateSession(teacherID, sessionTTL)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func (a *App) signupPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, http.StatusOK, "signup.html", nil)
}

func (a *App) signup(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("name"))
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	password := r.FormValue("password")
	fail := func(msg string) {
		a.render(w, http.StatusBadRequest, "signup.html", map[string]any{"Error": msg, "Name": name, "Email": email})
	}

	switch {
	case name == "" || email == "":
		fail("Name and email are required.")
		return
	case !strings.Contains(email, "@"):
		fail("Enter a valid email address.")
		return
	case len(password) < 8:
		fail("Password must be at least 8 characters.")
		return
	}

	hash, err := hashPassword(password)
	if err != nil {
		a.serverError(w, err)
		return
	}
	t, err := a.store.CreateTeacher(name, email, hash)
	if errors.Is(err, ErrEmailTaken) {
		fail("An account with that email already exists.")
		return
	}
	if err != nil {
		a.serverError(w, err)
		return
	}
	if err := a.startSession(w, r, t.ID); err != nil {
		a.serverError(w, err)
		return
	}
	http.Redirect(w, r, "/classes/new", http.StatusSeeOther)
}

func (a *App) loginPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, http.StatusOK, "login.html", nil)
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	t, ok := a.store.TeacherByEmail(email)
	if !ok || !checkPassword(r.FormValue("password"), t.PasswordHash) {
		a.render(w, http.StatusUnauthorized, "login.html", map[string]any{"Error": "Email or password is incorrect.", "Email": email})
		return
	}
	if err := a.startSession(w, r, t.ID); err != nil {
		a.serverError(w, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := a.store.DeleteSession(c.Value); err != nil {
			log.Print(err)
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (a *App) dashboard(w http.ResponseWriter, r *http.Request, t Teacher) {
	a.render(w, http.StatusOK, "dashboard.html", map[string]any{
		"Teacher": t,
		"Classes": a.store.ClassesForTeacher(t.ID),
	})
}

func (a *App) classForm(t Teacher, extra map[string]any) map[string]any {
	data := map[string]any{"Teacher": t, "YearGroups": yearGroups, "YearGroup": 0}
	for k, v := range extra {
		data[k] = v
	}
	return data
}

func (a *App) newClassPage(w http.ResponseWriter, r *http.Request, t Teacher) {
	a.render(w, http.StatusOK, "new_class.html", a.classForm(t, nil))
}

func (a *App) createClass(w http.ResponseWriter, r *http.Request, t Teacher) {
	name := strings.TrimSpace(r.FormValue("name"))
	year, _ := strconv.Atoi(r.FormValue("year_group"))
	fail := func(msg string) {
		a.render(w, http.StatusBadRequest, "new_class.html", a.classForm(t, map[string]any{
			"Error": msg, "Name": name, "YearGroup": year,
		}))
	}

	switch {
	case name == "":
		fail("Give the class a name.")
		return
	case year < 1 || year > 6:
		fail("Pick a year group between Year 1 and Year 6.")
		return
	}

	if _, err := a.store.CreateClass(t.ID, name, year); err != nil {
		a.serverError(w, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
