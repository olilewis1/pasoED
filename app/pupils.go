package main

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Pupil holds the minimum personal data: a first name or initials and an app-generated Student ID.
type Pupil struct {
	ID        int       `json:"id"`
	StudentID string    `json:"student_id"`
	ClassID   int       `json:"class_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

const (
	maxPupilNameLen   = 20
	studentIDLen      = 6
	studentIDAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O/1/I; 32 chars keeps byte%len unbiased
)

func newStudentID() string {
	b := make([]byte, studentIDLen)
	rand.Read(b)
	for i := range b {
		b[i] = studentIDAlphabet[int(b[i])%len(studentIDAlphabet)]
	}
	return string(b)
}

func normalizePupilName(name string) string {
	return strings.Join(strings.Fields(name), " ")
}

// checkPupilName allows a first name, initials, or a first name plus surname initial
// ("Sam", "SB", "Sam B"). It returns a message for the teacher, or "" if valid.
func checkPupilName(name string) string {
	if name == "" {
		return "Enter a first name or initials."
	}
	if utf8.RuneCountInString(name) > maxPupilNameLen {
		return fmt.Sprintf("Keep names to %d characters or fewer.", maxPupilNameLen)
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !strings.ContainsRune(" '-.", r) {
			return "Names can only contain letters, spaces, hyphens, apostrophes and full stops."
		}
	}
	words := strings.Fields(name)
	if len(words) > 2 || (len(words) == 2 && utf8.RuneCountInString(strings.TrimSuffix(words[1], ".")) > 1) {
		return `Use a first name or initials only, e.g. "Sam" or "Sam B".`
	}
	return ""
}

func (s *Store) ClassForTeacher(classID, teacherID int) (Class, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.data.Classes {
		if c.ID == classID && c.TeacherID == teacherID {
			return c, true
		}
	}
	return Class{}, false
}

func (s *Store) CreatePupil(classID int, name string) (Pupil, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	studentID := newStudentID()
	for s.studentIDTaken(studentID) {
		studentID = newStudentID()
	}
	prevID, prevPupils := s.data.LastID, s.data.Pupils
	s.data.LastID++
	p := Pupil{
		ID:        s.data.LastID,
		StudentID: studentID,
		ClassID:   classID,
		Name:      name,
		CreatedAt: time.Now().UTC(),
	}
	s.data.Pupils = append(s.data.Pupils, p)
	if err := s.save(); err != nil {
		s.data.LastID, s.data.Pupils = prevID, prevPupils
		return Pupil{}, err
	}
	return p, nil
}

func (s *Store) studentIDTaken(studentID string) bool {
	for _, p := range s.data.Pupils {
		if p.StudentID == studentID {
			return true
		}
	}
	return false
}

func (s *Store) PupilsInClass(classID int) []Pupil {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Pupil
	for _, p := range s.data.Pupils {
		if p.ClassID == classID {
			out = append(out, p)
		}
	}
	return out
}

// DeletePupil reports whether a pupil with that Student ID was found in the class.
func (s *Store) DeletePupil(classID int, studentID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.data.Pupils, func(p Pupil) bool { return p.StudentID == studentID && p.ClassID == classID })
	if i < 0 {
		return false, nil
	}
	prev := s.data.Pupils
	s.data.Pupils = slices.Concat(prev[:i], prev[i+1:])
	if err := s.save(); err != nil {
		s.data.Pupils = prev
		return false, err
	}
	return true, nil
}

// teacherClass loads the class in the URL, responding 404 if it isn't the teacher's.
func (a *App) teacherClass(w http.ResponseWriter, r *http.Request, t Teacher) (Class, bool) {
	if id, err := strconv.Atoi(r.PathValue("id")); err == nil {
		if c, ok := a.store.ClassForTeacher(id, t.ID); ok {
			return c, true
		}
	}
	http.NotFound(w, r)
	return Class{}, false
}

func (a *App) renderClass(w http.ResponseWriter, status int, t Teacher, c Class, extra map[string]any) {
	data := map[string]any{"Teacher": t, "Class": c, "Pupils": a.store.PupilsInClass(c.ID), "PupilName": ""}
	for k, v := range extra {
		data[k] = v
	}
	a.render(w, status, "class.html", data)
}

func (a *App) classPage(w http.ResponseWriter, r *http.Request, t Teacher) {
	c, ok := a.teacherClass(w, r, t)
	if !ok {
		return
	}
	a.renderClass(w, http.StatusOK, t, c, nil)
}

func (a *App) addPupil(w http.ResponseWriter, r *http.Request, t Teacher) {
	c, ok := a.teacherClass(w, r, t)
	if !ok {
		return
	}
	name := normalizePupilName(r.FormValue("name"))
	if msg := checkPupilName(name); msg != "" {
		a.renderClass(w, http.StatusBadRequest, t, c, map[string]any{"Error": msg, "PupilName": name})
		return
	}
	if _, err := a.store.CreatePupil(c.ID, name); err != nil {
		a.serverError(w, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/classes/%d", c.ID), http.StatusSeeOther)
}

func (a *App) removePupil(w http.ResponseWriter, r *http.Request, t Teacher) {
	c, ok := a.teacherClass(w, r, t)
	if !ok {
		return
	}
	removed, err := a.store.DeletePupil(c.ID, r.PathValue("studentID"))
	if err != nil {
		a.serverError(w, err)
		return
	}
	if !removed {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/classes/%d", c.ID), http.StatusSeeOther)
}
