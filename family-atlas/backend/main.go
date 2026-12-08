package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type app struct{ db *pgxpool.Pool }

type person struct {
	ID         string          `json:"id"`
	LegacyID   string          `json:"legacyId"`
	Name       *string         `json:"name"`
	ShortName  *string         `json:"shortName"`
	Years      *string         `json:"years"`
	Branch     *string         `json:"branch"`
	USBranch   *string         `json:"usBranch"`
	Generation *int            `json:"generation"`
	Position   json.RawMessage `json:"position"`
	Size       *float64        `json:"size"`
	Place      *string         `json:"place"`
	Summary    *string         `json:"summary"`
	Visibility string          `json:"visibility"`
}

type relationship struct {
	ID               string  `json:"id"`
	LegacyID         string  `json:"legacyId"`
	SourcePersonID   string  `json:"sourcePersonId"`
	TargetPersonID   string  `json:"targetPersonId"`
	RelationshipType string  `json:"type"`
	Proof            *string `json:"proof"`
	Note             *string `json:"note"`
}

type fact struct {
	ID          string  `json:"id"`
	LegacyID    string  `json:"legacyId"`
	PersonID    string  `json:"personId"`
	FactType    *string `json:"type"`
	EventDate   *string `json:"date"`
	Text        string  `json:"text"`
	Proof       *string `json:"proof"`
	SourceLabel *string `json:"sourceLabel"`
	SourceURL   *string `json:"sourceUrl"`
}

func main() {
	ctx := context.Background()
	db, err := openDatabase(ctx, os.Getenv("FAMILY_DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	if db != nil {
		defer db.Close()
	}

	service := &app{db: db}
	r := chi.NewRouter()
	r.Get("/health", service.health)
	r.Route("/api/v1/family", func(r chi.Router) {
		r.Get("/people", service.people)
		r.Get("/people/{id}", service.person)
		r.Get("/relationships", service.relationships)
		r.Get("/facts", service.facts)
		r.Get("/migrations", service.notImplemented)
		r.Get("/timeline", service.notImplemented)
		r.Get("/media/{id}", service.protectedMedia)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("family backend listening on :%s (database=%t)", port, db != nil)
	server := &http.Server{Addr: ":" + port, Handler: r, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(server.ListenAndServe())
}

func openDatabase(ctx context.Context, url string) (*pgxpool.Pool, error) {
	if strings.TrimSpace(url) == "" {
		return nil, nil
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func (a *app) health(w http.ResponseWriter, _ *http.Request) {
	status := http.StatusOK
	result := map[string]any{"status": "ok", "service": "family-backend", "database": a.db != nil}
	if a.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := a.db.Ping(ctx); err != nil {
			status = http.StatusServiceUnavailable
			result["status"] = "degraded"
			result["databaseError"] = err.Error()
		}
	}
	writeJSON(w, status, result)
}

func (a *app) people(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database_not_configured"})
		return
	}
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 200 {
			limit = parsed
		}
	}
	query := `SELECT id, legacy_id, name, short_name, years, branch, us_branch, generation, position, size, place, summary, public_visibility::text FROM family_people WHERE deleted_at IS NULL AND public_visibility = 'public' AND ($1 = '' OR name ILIKE '%' || $1 || '%' OR short_name ILIKE '%' || $1 || '%') ORDER BY generation NULLS LAST, lower(COALESCE(short_name, name, legacy_id)) LIMIT $2`
	rows, err := a.db.Query(r.Context(), query, r.URL.Query().Get("search"), limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "people_query_failed"})
		return
	}
	items, err := scanPeople(rows)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "people_query_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "limit": limit})
}

func (a *app) person(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database_not_configured"})
		return
	}
	query := `SELECT id, legacy_id, name, short_name, years, branch, us_branch, generation, position, size, place, summary, public_visibility::text FROM family_people WHERE deleted_at IS NULL AND public_visibility = 'public' AND (legacy_id = $1 OR id::text = $1) LIMIT 1`
	var item person
	err := scanPerson(a.db.QueryRow(r.Context(), query, chi.URLParam(r, "id")), &item)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "person_not_found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "person_query_failed"})
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (a *app) relationships(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database_not_configured"})
		return
	}
	query := `SELECT id, legacy_id, source_person_id, target_person_id, relationship_type, proof::text, note FROM family_relationships WHERE deleted_at IS NULL AND visibility = 'public' ORDER BY relationship_type, legacy_id`
	rows, err := a.db.Query(r.Context(), query)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "relationships_query_failed"})
		return
	}
	defer rows.Close()
	items := []relationship{}
	for rows.Next() {
		var item relationship
		if err := rows.Scan(&item.ID, &item.LegacyID, &item.SourcePersonID, &item.TargetPersonID, &item.RelationshipType, &item.Proof, &item.Note); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "relationships_scan_failed"})
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "relationships_scan_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *app) facts(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database_not_configured"})
		return
	}
	query := `SELECT id, legacy_id, person_id, fact_type, event_date, text, proof::text, source_label, source_url FROM family_facts WHERE deleted_at IS NULL AND visibility = 'public' AND ($1 = '' OR person_id::text = $1 OR legacy_id = $1) ORDER BY event_date NULLS LAST, legacy_id`
	rows, err := a.db.Query(r.Context(), query, r.URL.Query().Get("person"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "facts_query_failed"})
		return
	}
	defer rows.Close()
	items := []fact{}
	for rows.Next() {
		var item fact
		if err := rows.Scan(&item.ID, &item.LegacyID, &item.PersonID, &item.FactType, &item.EventDate, &item.Text, &item.Proof, &item.SourceLabel, &item.SourceURL); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "facts_scan_failed"})
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "facts_scan_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type rowScanner interface{ Scan(...any) error }

func scanPerson(row rowScanner, out *person) error {
	return row.Scan(&out.ID, &out.LegacyID, &out.Name, &out.ShortName, &out.Years, &out.Branch, &out.USBranch, &out.Generation, &out.Position, &out.Size, &out.Place, &out.Summary, &out.Visibility)
}

func scanPeople(rows pgx.Rows) ([]person, error) {
	defer rows.Close()
	items := []person{}
	for rows.Next() {
		var item person
		if err := scanPerson(rows, &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *app) protectedMedia(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(r.Header.Get("Authorization")) == "" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication_required"})
		return
	}
	writeJSON(w, http.StatusForbidden, map[string]string{"error": "membership_check_not_configured", "id": chi.URLParam(r, "id")})
}

func (a *app) notImplemented(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "endpoint_not_implemented"})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
