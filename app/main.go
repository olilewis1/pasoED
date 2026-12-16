package main

import (
	"embed"
	"html/template"
	"log"
	"net/http"
	"os"
)

//go:embed templates/*.html
var templateFS embed.FS

func newApp(store *Store) *App {
	return &App{
		store: store,
		tmpl:  template.Must(template.ParseFS(templateFS, "templates/*.html")),
	}
}

func main() {
	dataPath := envOr("PASOED_DATA", "data.json")
	addr := envOr("PASOED_ADDR", ":8080")

	store, err := OpenStore(dataPath)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("pasoED listening on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, newApp(store).routes()))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
