package main

// Subject slugs match the file names in curriculum/files.
type Subject struct {
	Slug    string
	Name    string
	MinYear int
}

var subjects = []Subject{
	{"english", "English", 1},
	{"mathematics", "Mathematics", 1},
	{"science", "Science", 1},
	{"art-and-design", "Art and design", 1},
	{"computing", "Computing", 1},
	{"design-and-technology", "Design and technology", 1},
	{"geography", "Geography", 1},
	{"history", "History", 1},
	{"languages-progammes", "Languages", 3}, // KS2 only
	{"music", "Music", 1},
	{"physical-education", "Physical education", 1},
}

var yearGroups = []int{1, 2, 3, 4, 5, 6}

func subjectBySlug(slug string) (Subject, bool) {
	for _, s := range subjects {
		if s.Slug == slug {
			return s, true
		}
	}
	return Subject{}, false
}

func keyStage(year int) int {
	if year <= 2 {
		return 1
	}
	return 2
}

// Subjects returns every subject the class's year group studies.
func (c Class) Subjects() []Subject {
	var out []Subject
	for _, s := range subjects {
		if c.YearGroup >= s.MinYear {
			out = append(out, s)
		}
	}
	return out
}

func (c Class) KeyStage() int {
	return keyStage(c.YearGroup)
}
