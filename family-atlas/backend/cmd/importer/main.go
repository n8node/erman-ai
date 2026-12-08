package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type snapshot struct {
	Nodes      []node          `json:"nodes"`
	Edges      []edge          `json:"edges"`
	Scans      []scan          `json:"scans"`
	Cities     map[string]city `json:"cities"`
	Migrations []migration     `json:"migrations"`
}
type node struct {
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
	Facts      []fact          `json:"facts"`
	Avatar     *string         `json:"avatar"`
	ScanIDs    []string        `json:"scanIds"`
}
type fact struct {
	Date        string `json:"date"`
	Type        string `json:"type"`
	Text        string `json:"text"`
	SourceLabel string `json:"sourceLabel"`
	SourceURL   string `json:"sourceUrl"`
}
type edge struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Type   string `json:"type"`
	Proof  string `json:"proof"`
	Note   string `json:"note"`
}
type scan struct {
	LegacyID           string `json:"legacyId"`
	File               string `json:"file"`
	Title              string `json:"title"`
	Caption            string `json:"caption"`
	MediaCategory      string `json:"mediaCategory"`
	Visibility         string `json:"visibility"`
	RequiresMembership bool   `json:"requiresMembership"`
}
type city struct {
	Name   string  `json:"name"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Region string  `json:"region"`
}
type migration struct {
	PersonID string `json:"personId"`
	Birth    *int   `json:"birth"`
	Death    *int   `json:"death"`
	Stops    []stop `json:"stops"`
}
type stop struct {
	Year int    `json:"year"`
	City string `json:"city"`
	Note string `json:"note"`
}

func main() {
	defaultSnapshot := filepath.Join("..", "..", "import", "normalized", "legacy-snapshot.json")
	snapshotPath := flag.String("snapshot", defaultSnapshot, "normalized snapshot path")
	dryRun := flag.Bool("dry-run", false, "validate and count without database writes")
	flag.Parse()

	data, err := os.ReadFile(*snapshotPath)
	if err != nil {
		log.Fatal(err)
	}
	var input snapshot
	if err := json.Unmarshal(data, &input); err != nil {
		log.Fatal(err)
	}
	if *dryRun {
		fmt.Printf("people=%d relationships=%d facts=%d media=%d cities=%d migrations=%d\n", len(input.Nodes), len(input.Edges), factCount(input.Nodes), len(input.Scans), len(input.Cities), len(input.Migrations))
		return
	}

	url := os.Getenv("FAMILY_DATABASE_URL")
	if strings.TrimSpace(url) == "" {
		log.Fatal("FAMILY_DATABASE_URL is required unless --dry-run is used")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		log.Fatal(err)
	}
	if err := importSnapshot(ctx, db, input); err != nil {
		log.Fatal(err)
	}
	log.Printf("imported people=%d relationships=%d facts=%d media=%d cities=%d migrations=%d", len(input.Nodes), len(input.Edges), factCount(input.Nodes), len(input.Scans), len(input.Cities), len(input.Migrations))
}

func factCount(nodes []node) int {
	total := 0
	for _, item := range nodes {
		total += len(item.Facts)
	}
	return total
}

func importSnapshot(ctx context.Context, db *pgxpool.Pool, input snapshot) error {
	tx, err := db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	people := map[string]string{}
	for _, item := range input.Nodes {
		var id string
		err = tx.QueryRow(ctx, `INSERT INTO family_people (legacy_id,name,short_name,years,branch,us_branch,generation,position,size,place,summary) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT (legacy_id) DO UPDATE SET name=EXCLUDED.name, short_name=EXCLUDED.short_name, years=EXCLUDED.years, branch=EXCLUDED.branch, us_branch=EXCLUDED.us_branch, generation=EXCLUDED.generation, position=EXCLUDED.position, size=EXCLUDED.size, place=EXCLUDED.place, summary=EXCLUDED.summary, version=family_people.version+1, updated_at=now() RETURNING id`, item.LegacyID, item.Name, item.ShortName, item.Years, item.Branch, item.USBranch, item.Generation, nullableJSON(item.Position), item.Size, item.Place, item.Summary).Scan(&id)
		if err != nil {
			return fmt.Errorf("person %s: %w", item.LegacyID, err)
		}
		people[item.LegacyID] = id
		for index, value := range item.Facts {
			if err := upsertFact(ctx, tx, id, item.LegacyID, index, value); err != nil {
				return err
			}
		}
	}

	media := map[string]string{}
	for _, item := range input.Scans {
		var id string
		key := "legacy/" + item.LegacyID + "/" + filepath.Base(item.File)
		err = tx.QueryRow(ctx, `INSERT INTO family_media (legacy_id,storage_key,media_category,title,caption,visibility,requires_membership) VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (legacy_id) DO UPDATE SET storage_key=EXCLUDED.storage_key, media_category=EXCLUDED.media_category, title=EXCLUDED.title, caption=EXCLUDED.caption, visibility=EXCLUDED.visibility, requires_membership=EXCLUDED.requires_membership, version=family_media.version+1, updated_at=now() RETURNING id`, item.LegacyID, key, item.MediaCategory, item.Title, item.Caption, item.Visibility, item.RequiresMembership).Scan(&id)
		if err != nil {
			return fmt.Errorf("media %s: %w", item.LegacyID, err)
		}
		media[item.LegacyID] = id
	}
	for _, item := range input.Nodes {
		personID := people[item.LegacyID]
		for order, scanID := range item.ScanIDs {
			if mediaID := media[scanID]; mediaID != "" {
				_, err = tx.Exec(ctx, `INSERT INTO family_person_media (person_id,media_id,sort_order) VALUES ($1,$2,$3) ON CONFLICT (person_id,media_id) DO UPDATE SET sort_order=EXCLUDED.sort_order`, personID, mediaID, order)
				if err != nil {
					return err
				}
			}
		}
	}

	for index, item := range input.Edges {
		source, target := people[item.Source], people[item.Target]
		if source == "" || target == "" {
			return fmt.Errorf("relationship references missing person: %s -> %s", item.Source, item.Target)
		}
		_, err = tx.Exec(ctx, `INSERT INTO family_relationships (legacy_id,source_person_id,target_person_id,relationship_type,proof,note) VALUES ($1,$2,$3,$4,NULLIF($5,'')::family_proof,$6) ON CONFLICT (legacy_id) DO UPDATE SET source_person_id=EXCLUDED.source_person_id,target_person_id=EXCLUDED.target_person_id,relationship_type=EXCLUDED.relationship_type,proof=EXCLUDED.proof,note=EXCLUDED.note,version=family_relationships.version+1,updated_at=now()`, fmt.Sprintf("edge-%d", index), source, target, item.Type, item.Proof, item.Note)
		if err != nil {
			return err
		}
	}

	cities := map[string]string{}
	for key, item := range input.Cities {
		var id string
		err = tx.QueryRow(ctx, `INSERT INTO family_cities (legacy_id,name,latitude,longitude,region) VALUES ($1,$2,$3,$4,$5) ON CONFLICT (legacy_id) DO UPDATE SET name=EXCLUDED.name,latitude=EXCLUDED.latitude,longitude=EXCLUDED.longitude,region=EXCLUDED.region RETURNING id`, key, item.Name, item.Lat, item.Lon, item.Region).Scan(&id)
		if err != nil {
			return err
		}
		cities[key] = id
	}
	for _, item := range input.Migrations {
		personID := people[item.PersonID]
		if personID == "" {
			continue
		}
		var timelineID string
		legacyID := "timeline-" + item.PersonID
		if err := tx.QueryRow(ctx, `INSERT INTO family_migration_timelines (legacy_id,person_id,birth_year,death_year) VALUES ($1,$2,$3,$4) ON CONFLICT (legacy_id) DO UPDATE SET person_id=EXCLUDED.person_id,birth_year=EXCLUDED.birth_year,death_year=EXCLUDED.death_year RETURNING id`, legacyID, personID, item.Birth, item.Death).Scan(&timelineID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM family_migration_stops WHERE timeline_id=$1`, timelineID); err != nil {
			return err
		}
		for _, value := range item.Stops {
			if cities[value.City] == "" {
				return fmt.Errorf("unknown migration city: %s", value.City)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO family_migration_stops (timeline_id,year,city_id,note) VALUES ($1,$2,$3,$4)`, timelineID, value.Year, cities[value.City], value.Note); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

func upsertFact(ctx context.Context, tx pgx.Tx, personID, personLegacy string, index int, item fact) error {
	legacyID := fmt.Sprintf("%s-fact-%d", personLegacy, index)
	_, err := tx.Exec(ctx, `INSERT INTO family_facts (person_id,legacy_id,fact_type,event_date,text,proof,source_label,source_url) VALUES ($1,$2,$3,$4,$5,NULLIF($6,'')::family_proof,$7,$8) ON CONFLICT (legacy_id) DO UPDATE SET person_id=EXCLUDED.person_id,fact_type=EXCLUDED.fact_type,event_date=EXCLUDED.event_date,text=EXCLUDED.text,proof=EXCLUDED.proof,source_label=EXCLUDED.source_label,source_url=EXCLUDED.source_url,version=family_facts.version+1,updated_at=now()`, personID, legacyID, item.Type, item.Date, item.Text, item.Type, item.SourceLabel, item.SourceURL)
	return err
}

func nullableJSON(value json.RawMessage) any {
	if len(value) == 0 || string(value) == "null" {
		return nil
	}
	return value
}
