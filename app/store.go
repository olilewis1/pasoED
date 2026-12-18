package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"sync"
	"time"
)

type Teacher struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	PasswordHash string `json:"password_hash"`
}

type Class struct {
	ID        int       `json:"id"`
	TeacherID int       `json:"teacher_id"`
	Name      string    `json:"name"`
	YearGroup int       `json:"year_group"`
	CreatedAt time.Time `json:"created_at"`
}

type storedSession struct {
	TeacherID int       `json:"teacher_id"`
	Expires   time.Time `json:"expires"`
}

var ErrEmailTaken = errors.New("email already registered")

type storeData struct {
	LastID   int                      `json:"last_id"`
	Teachers []Teacher                `json:"teachers"`
	Classes  []Class                  `json:"classes"`
	Pupils   []Pupil                  `json:"pupils"`
	Sessions map[string]storedSession `json:"sessions"`
}

// Store keeps all app data in a single JSON file.
type Store struct {
	mu   sync.Mutex
	path string
	data storeData
}

func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err := json.Unmarshal(b, &s.data); err != nil {
			return nil, err
		}
	}
	if s.data.Sessions == nil {
		s.data.Sessions = map[string]storedSession{}
	}
	return s, nil
}

func (s *Store) save() error {
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) CreateTeacher(name, email, passwordHash string) (Teacher, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.data.Teachers {
		if t.Email == email {
			return Teacher{}, ErrEmailTaken
		}
	}
	prevID, prevTeachers := s.data.LastID, s.data.Teachers
	s.data.LastID++
	t := Teacher{ID: s.data.LastID, Name: name, Email: email, PasswordHash: passwordHash}
	s.data.Teachers = append(s.data.Teachers, t)
	if err := s.save(); err != nil {
		s.data.LastID, s.data.Teachers = prevID, prevTeachers
		return Teacher{}, err
	}
	return t, nil
}

func (s *Store) TeacherByEmail(email string) (Teacher, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.data.Teachers {
		if t.Email == email {
			return t, true
		}
	}
	return Teacher{}, false
}

func (s *Store) TeacherByID(id int) (Teacher, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.data.Teachers {
		if t.ID == id {
			return t, true
		}
	}
	return Teacher{}, false
}

func (s *Store) CreateClass(teacherID int, name string, yearGroup int) (Class, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prevID, prevClasses := s.data.LastID, s.data.Classes
	s.data.LastID++
	c := Class{
		ID:        s.data.LastID,
		TeacherID: teacherID,
		Name:      name,
		YearGroup: yearGroup,
		CreatedAt: time.Now().UTC(),
	}
	s.data.Classes = append(s.data.Classes, c)
	if err := s.save(); err != nil {
		s.data.LastID, s.data.Classes = prevID, prevClasses
		return Class{}, err
	}
	return c, nil
}

func (s *Store) ClassesForTeacher(teacherID int) []Class {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Class
	for _, c := range s.data.Classes {
		if c.TeacherID == teacherID {
			out = append(out, c)
		}
	}
	return out
}

// sessionKey hashes the cookie token so data.json never holds a usable token.
func sessionKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateSession stores a new session and returns the token for the cookie.
func (s *Store) CreateSession(teacherID int, ttl time.Duration) (string, error) {
	token := rand.Text()
	key := sessionKey(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, sess := range s.data.Sessions {
		if now.After(sess.Expires) {
			delete(s.data.Sessions, k)
		}
	}
	s.data.Sessions[key] = storedSession{TeacherID: teacherID, Expires: now.Add(ttl)}
	if err := s.save(); err != nil {
		delete(s.data.Sessions, key)
		return "", err
	}
	return token, nil
}

func (s *Store) SessionTeacher(token string) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.data.Sessions[sessionKey(token)]
	if !ok || time.Now().After(sess.Expires) {
		return 0, false
	}
	return sess.TeacherID, true
}

func (s *Store) DeleteSession(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := sessionKey(token)
	if _, ok := s.data.Sessions[key]; !ok {
		return nil
	}
	delete(s.data.Sessions, key)
	return s.save()
}
