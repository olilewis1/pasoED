package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"regexp"
	"strings"
)

var subjects = []string{
	"english", "mathematics", "science", "art-and-design", "computing",
	"design-and-technology", "geography", "history", "languages-progammes", // GOV.UK's typo
	"music", "physical-education",
}

var (
	blockTag = regexp.MustCompile(`(?i)</?(p|li|h[1-6]|tr|br)[^>]*>`)
	anyTag   = regexp.MustCompile(`<[^>]+>`)
	blank    = regexp.MustCompile(`\n\s*\n+`)
)

func fetch(subject string) (string, error) {
	slug := "national-curriculum-in-england-" + subject
	if !strings.HasSuffix(subject, "-progammes") {
		slug += "-programmes"
	}
	slug += "-of-study"
	url := "https://www.gov.uk/api/content/government/publications/" + slug + "/" + slug

	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", url, resp.Status)
	}
	var doc struct {
		Details struct {
			Body string `json:"body"`
		} `json:"details"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return "", err
	}
	text := blockTag.ReplaceAllString(doc.Details.Body, "\n")
	text = html.UnescapeString(anyTag.ReplaceAllString(text, ""))
	return strings.TrimSpace(blank.ReplaceAllString(text, "\n\n")), nil
}

func main() {
	for _, s := range subjects {
		text, err := fetch(s)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		os.WriteFile("./files/"+s+".txt", []byte(text), 0o644)
		fmt.Printf("%s: %d chars\n", s, len(text))
	}
}