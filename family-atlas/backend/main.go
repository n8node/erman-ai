package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type app struct {
	db            *pgxpool.Pool
	sessionSecret []byte
}

type familyIdentity struct {
	UserID       string
	MembershipID string
	Role         string
}

type familyClaims struct {
	Email string `json:"email,omitempty"`
	jwt.RegisteredClaims
}

type identityContextKey struct{}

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
	MediaCount int             `json:"mediaCount"`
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

type migrationStop struct {
	Year int    `json:"year"`
	City string `json:"city"`
	Note string `json:"note,omitempty"`
}

type migrationTimeline struct {
	ID        string          `json:"id"`
	LegacyID  string          `json:"legacyId"`
	PersonID  string          `json:"personId"`
	BirthYear *int            `json:"birthYear,omitempty"`
	DeathYear *int            `json:"deathYear,omitempty"`
	Stops     []migrationStop `json:"stops"`
}

type timelineEvent struct {
	ID          string  `json:"id"`
	LegacyID    string  `json:"legacyId"`
	EventYear   *int    `json:"eventYear,omitempty"`
	EventDate   *string `json:"eventDate,omitempty"`
	Title       string  `json:"title"`
	Description *string `json:"description,omitempty"`
	City        *string `json:"city,omitempty"`
	Proof       string  `json:"proof"`
	SortOrder   int     `json:"sortOrder"`
}

type mediaMetadata struct {
	ID                 string  `json:"id"`
	LegacyID           *string `json:"legacyId,omitempty"`
	MediaCategory      string  `json:"mediaCategory"`
	MimeType           *string `json:"mimeType,omitempty"`
	Title              *string `json:"title,omitempty"`
	Caption            *string `json:"caption,omitempty"`
	Visibility         string  `json:"visibility"`
	RequiresMembership bool    `json:"requiresMembership"`
	URL                string  `json:"url,omitempty"`
}

type mediaRow struct {
	mediaMetadata
	StorageKey string
}

func mediaFilePath(root, storageKey string) (string, error) {
	root = filepath.Clean(strings.TrimSpace(root))
	if root == "." || root == "" {
		return "", errors.New("media root is not configured")
	}
	key := filepath.FromSlash(strings.TrimSpace(storageKey))
	if key == "" || filepath.IsAbs(key) || filepath.VolumeName(key) != "" || strings.HasPrefix(key, string(filepath.Separator)) || strings.HasPrefix(key, "/") || strings.HasPrefix(key, "\\") {
		return "", errors.New("invalid media storage key")
	}
	path := filepath.Clean(filepath.Join(root, key))
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("media storage key escapes root")
	}
	return path, nil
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

	service := &app{db: db, sessionSecret: []byte(strings.TrimSpace(os.Getenv("FAMILY_SESSION_SECRET")))}
	r := chi.NewRouter()
	r.Get("/health", service.health)
	r.Route("/api/v1/family", func(r chi.Router) {
		r.With(service.requireMembership).Get("/auth/me", service.authMe)
		r.Get("/people", service.people)
		r.Get("/people/{id}", service.person)
		r.Get("/relationships", service.relationships)
		r.Get("/facts", service.facts)
		r.Get("/migrations", service.migrations)
		r.Get("/timeline", service.timeline)
		r.With(service.requireMembership).Get("/people/{id}/media", service.personMedia)
		r.With(service.requireMembership).Get("/media/{id}", service.protectedMedia)
		r.With(service.requireMembership).Head("/media/{id}", service.protectedMedia)
		r.With(service.requireMembership).Get("/media/{id}/signed-url", service.signedMediaURL)
		r.Get("/media/{id}/signed", service.signedMedia)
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
	query := `SELECT p.id, p.legacy_id, p.name, p.short_name, p.years, p.branch, p.us_branch, p.generation, p.position, p.size, p.place, p.summary, COALESCE(media.media_count, 0), p.public_visibility::text FROM family_people p LEFT JOIN (SELECT person_id, COUNT(*) AS media_count FROM family_person_media GROUP BY person_id) media ON media.person_id = p.id WHERE p.deleted_at IS NULL AND p.public_visibility = 'public' AND ($1 = '' OR p.name ILIKE '%' || $1 || '%' OR p.short_name ILIKE '%' || $1 || '%') ORDER BY p.generation NULLS LAST, lower(COALESCE(p.short_name, p.name, p.legacy_id)) LIMIT $2`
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
	query := `SELECT p.id, p.legacy_id, p.name, p.short_name, p.years, p.branch, p.us_branch, p.generation, p.position, p.size, p.place, p.summary, COALESCE(media.media_count, 0), p.public_visibility::text FROM family_people p LEFT JOIN (SELECT person_id, COUNT(*) AS media_count FROM family_person_media GROUP BY person_id) media ON media.person_id = p.id WHERE p.deleted_at IS NULL AND p.public_visibility = 'public' AND (p.legacy_id = $1 OR p.id::text = $1) LIMIT 1`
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
	return row.Scan(&out.ID, &out.LegacyID, &out.Name, &out.ShortName, &out.Years, &out.Branch, &out.USBranch, &out.Generation, &out.Position, &out.Size, &out.Place, &out.Summary, &out.MediaCount, &out.Visibility)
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
	if _, ok := identityFromContext(r.Context()); !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication_required"})
		return
	}
	if a.db == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database_not_configured"})
		return
	}

	query := `SELECT id::text, legacy_id, storage_key, media_category, mime_type, title, caption, visibility::text, requires_membership FROM family_media WHERE deleted_at IS NULL AND (id::text = $1 OR legacy_id = $1) LIMIT 1`
	var item mediaMetadata
	var storageKey string
	err := a.db.QueryRow(r.Context(), query, chi.URLParam(r, "id")).Scan(
		&item.ID,
		&item.LegacyID,
		&storageKey,
		&item.MediaCategory,
		&item.MimeType,
		&item.Title,
		&item.Caption,
		&item.Visibility,
		&item.RequiresMembership,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "media_not_found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "media_query_failed"})
		return
	}

	root := strings.TrimSpace(os.Getenv("FAMILY_MEDIA_ROOT"))
	path, err := mediaFilePath(root, storageKey)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "private_media_storage_not_configured"})
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "media_file_not_found"})
		return
	}
	resolvedRoot, rootErr := filepath.EvalSymlinks(root)
	resolvedPath, pathErr := filepath.EvalSymlinks(path)
	if rootErr != nil || pathErr != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "media_file_not_found"})
		return
	}
	if _, err := mediaFilePath(resolvedRoot, strings.TrimPrefix(resolvedPath, resolvedRoot+string(filepath.Separator))); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "media_file_not_found"})
		return
	}

	contentType := "application/octet-stream"
	if item.MimeType != nil && strings.TrimSpace(*item.MimeType) != "" {
		contentType = *item.MimeType
	} else if file, openErr := os.Open(path); openErr == nil {
		var header [512]byte
		n, readErr := file.Read(header[:])
		file.Close()
		if readErr == nil || n > 0 {
			contentType = http.DetectContentType(header[:n])
		}
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `inline; filename="`+filepath.Base(path)+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeFile(w, r, path)
}

func (a *app) personMedia(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database_not_configured"})
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT m.id::text, m.legacy_id, m.media_category, m.mime_type, m.title, m.caption, m.visibility::text, m.requires_membership FROM family_media m JOIN family_person_media pm ON pm.media_id=m.id WHERE pm.person_id::text=$1 AND m.deleted_at IS NULL ORDER BY pm.sort_order, m.title`, chi.URLParam(r, "id"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "media_query_failed"})
		return
	}
	defer rows.Close()
	items := []mediaMetadata{}
	for rows.Next() {
		var item mediaMetadata
		if err := rows.Scan(&item.ID, &item.LegacyID, &item.MediaCategory, &item.MimeType, &item.Title, &item.Caption, &item.Visibility, &item.RequiresMembership); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "media_scan_failed"})
			return
		}
		item.URL = "/api/family/media/" + item.ID
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "media_scan_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *app) signedMediaURL(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database_not_configured"})
		return
	}
	var id string
	err := a.db.QueryRow(r.Context(), `SELECT id::text FROM family_media WHERE deleted_at IS NULL AND (id::text=$1 OR legacy_id=$1) LIMIT 1`, chi.URLParam(r, "id")).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "media_not_found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "media_query_failed"})
		return
	}
	expires := time.Now().Add(5 * time.Minute).Unix()
	signature := mediaSignature(a.sessionSecret, id, expires)
	writeJSON(w, http.StatusOK, map[string]any{"url": "/api/family/media/" + id + "/signed?expires=" + strconv.FormatInt(expires, 10) + "&signature=" + signature, "expiresAt": expires})
}

func (a *app) signedMedia(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	expires, err := strconv.ParseInt(r.URL.Query().Get("expires"), 10, 64)
	if err != nil || expires < time.Now().Unix() || !hmac.Equal([]byte(r.URL.Query().Get("signature")), []byte(mediaSignature(a.sessionSecret, id, expires))) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_media_signature"})
		return
	}
	// Signed URLs are capabilities, but the backing media route remains the
	// single implementation of root/symlink/content checks. The capability is
	// accepted only here and is never forwarded to storage.
	if a.db == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database_not_configured"})
		return
	}
	var item mediaMetadata
	var storageKey string
	err = a.db.QueryRow(r.Context(), `SELECT id::text, legacy_id, storage_key, media_category, mime_type, title, caption, visibility::text, requires_membership FROM family_media WHERE deleted_at IS NULL AND (id::text=$1 OR legacy_id=$1) LIMIT 1`, id).Scan(&item.ID, &item.LegacyID, &storageKey, &item.MediaCategory, &item.MimeType, &item.Title, &item.Caption, &item.Visibility, &item.RequiresMembership)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "media_not_found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "media_query_failed"})
		return
	}
	servePrivateMedia(w, r, item, storageKey)
}

func mediaSignature(secret []byte, id string, expires int64) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(id + ":" + strconv.FormatInt(expires, 10)))
	return fmt.Sprintf("%x", mac.Sum(nil))
}

func servePrivateMedia(w http.ResponseWriter, r *http.Request, item mediaMetadata, storageKey string) {
	root := strings.TrimSpace(os.Getenv("FAMILY_MEDIA_ROOT"))
	path, err := mediaFilePath(root, storageKey)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "private_media_storage_not_configured"})
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "media_file_not_found"})
		return
	}
	resolvedRoot, rootErr := filepath.EvalSymlinks(root)
	resolvedPath, pathErr := filepath.EvalSymlinks(path)
	if rootErr != nil || pathErr != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "media_file_not_found"})
		return
	}
	if _, err := mediaFilePath(resolvedRoot, strings.TrimPrefix(resolvedPath, resolvedRoot+string(filepath.Separator))); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "media_file_not_found"})
		return
	}
	contentType := "application/octet-stream"
	if item.MimeType != nil && strings.TrimSpace(*item.MimeType) != "" {
		contentType = *item.MimeType
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `inline; filename="`+filepath.Base(path)+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeFile(w, r, path)
}

func (a *app) requireMembership(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(a.sessionSecret) == 0 {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "family_session_not_configured"})
			return
		}
		token := bearerToken(r.Header.Get("Authorization"))
		if token == "" {
			if cookie, err := r.Cookie("family_session"); err == nil {
				token = cookie.Value
			}
		}
		if token == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication_required"})
			return
		}
		claims, err := parseFamilyToken(token, a.sessionSecret)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_family_session"})
			return
		}
		if a.db == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database_not_configured"})
			return
		}
		var identity familyIdentity
		err = a.db.QueryRow(r.Context(), `SELECT id::text, role::text FROM family_memberships WHERE erman_user_id=$1 AND status='active'`, claims.Subject).Scan(&identity.MembershipID, &identity.Role)
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "active_family_membership_required"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "membership_query_failed"})
			return
		}
		identity.UserID = claims.Subject
		ctx := context.WithValue(r.Context(), identityContextKey{}, identity)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *app) authMe(w http.ResponseWriter, r *http.Request) {
	identity, ok := identityFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication_required"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"userId":       identity.UserID,
		"membershipId": identity.MembershipID,
		"role":         identity.Role,
		"status":       "active",
	})
}

func parseFamilyToken(raw string, secret []byte) (*familyClaims, error) {
	claims := &familyClaims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected signing method")
		}
		return secret, nil
	}, jwt.WithAudience("family"), jwt.WithIssuer("erman.ai"))
	if err != nil || !token.Valid || claims.Subject == "" {
		if err == nil {
			err = errors.New("invalid family token")
		}
		return nil, err
	}
	return claims, nil
}

func bearerToken(header string) string {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}

func identityFromContext(ctx context.Context) (familyIdentity, bool) {
	identity, ok := ctx.Value(identityContextKey{}).(familyIdentity)
	return identity, ok
}

func (a *app) migrations(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database_not_configured"})
		return
	}

	personFilter := r.URL.Query().Get("person")
	cityFilter := r.URL.Query().Get("city")
	limit := queryLimit(r, 100)
	query := `
		SELECT t.id, t.legacy_id, t.person_id::text, t.birth_year, t.death_year,
		       s.year, c.name, s.note
		FROM family_migration_timelines t
		JOIN family_people p ON p.id = t.person_id AND p.deleted_at IS NULL
		LEFT JOIN family_migration_stops s ON s.timeline_id = t.id
		LEFT JOIN family_cities c ON c.id = s.city_id
		WHERE t.visibility = 'public'
		  AND ($1 = '' OR t.person_id::text = $1 OR p.legacy_id = $1)
		  AND ($2 = '' OR c.legacy_id = $2 OR c.name ILIKE '%' || $2 || '%')
		ORDER BY t.birth_year NULLS LAST, t.legacy_id, s.year NULLS LAST
		LIMIT $3`
	rows, err := a.db.Query(r.Context(), query, personFilter, cityFilter, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "migrations_query_failed"})
		return
	}
	defer rows.Close()

	items := make([]migrationTimeline, 0)
	indexes := make(map[string]int)
	for rows.Next() {
		var item migrationTimeline
		var stopYear *int
		var stopCity, stopNote *string
		if err := rows.Scan(&item.ID, &item.LegacyID, &item.PersonID, &item.BirthYear, &item.DeathYear, &stopYear, &stopCity, &stopNote); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "migrations_scan_failed"})
			return
		}
		index, exists := indexes[item.ID]
		if !exists {
			index = len(items)
			indexes[item.ID] = index
			item.Stops = make([]migrationStop, 0)
			items = append(items, item)
		}
		if stopYear != nil && stopCity != nil {
			items[index].Stops = append(items[index].Stops, migrationStop{Year: *stopYear, City: *stopCity, Note: stringValue(stopNote)})
		}
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "migrations_scan_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "limit": limit})
}

func (a *app) timeline(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database_not_configured"})
		return
	}
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	limit := queryLimit(r, 200)
	query := `
		SELECT e.id, e.legacy_id, e.event_year, e.event_date::text, e.title,
		       e.description, c.name, e.proof::text, e.sort_order
		FROM family_timeline_events e
		LEFT JOIN family_cities c ON c.id = e.city_id
		WHERE e.visibility = 'public'
		  AND ($1 = '' OR COALESCE(e.event_year, EXTRACT(YEAR FROM e.event_date)::integer) >= $1::integer)
		  AND ($2 = '' OR COALESCE(e.event_year, EXTRACT(YEAR FROM e.event_date)::integer) <= $2::integer)
		ORDER BY COALESCE(e.event_year, EXTRACT(YEAR FROM e.event_date)::integer) NULLS LAST, e.sort_order, e.legacy_id
		LIMIT $3`
	rows, err := a.db.Query(r.Context(), query, from, to, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "timeline_query_failed"})
		return
	}
	defer rows.Close()
	items := make([]timelineEvent, 0)
	for rows.Next() {
		var item timelineEvent
		if err := rows.Scan(&item.ID, &item.LegacyID, &item.EventYear, &item.EventDate, &item.Title, &item.Description, &item.City, &item.Proof, &item.SortOrder); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "timeline_scan_failed"})
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "timeline_scan_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "limit": limit})
}

func queryLimit(r *http.Request, fallback int) int {
	limit := fallback
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 500 {
			limit = parsed
		}
	}
	return limit
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (a *app) notImplemented(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "endpoint_not_implemented"})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
