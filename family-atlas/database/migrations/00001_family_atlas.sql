BEGIN;

CREATE EXTENSION IF NOT EXISTS pgcrypto;

DO $$ BEGIN CREATE TYPE family_visibility AS ENUM ('public', 'family', 'restricted', 'private'); EXCEPTION WHEN duplicate_object THEN NULL; END $$;
DO $$ BEGIN CREATE TYPE family_proof AS ENUM ('doc', 'logic', 'hypo'); EXCEPTION WHEN duplicate_object THEN NULL; END $$;
DO $$ BEGIN CREATE TYPE family_membership_status AS ENUM ('invited', 'active', 'suspended', 'revoked'); EXCEPTION WHEN duplicate_object THEN NULL; END $$;
DO $$ BEGIN CREATE TYPE family_role AS ENUM ('family_viewer', 'family_member', 'family_editor', 'family_admin'); EXCEPTION WHEN duplicate_object THEN NULL; END $$;

CREATE TABLE IF NOT EXISTS family_people (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), legacy_id text NOT NULL UNIQUE,
  name text, short_name text, years text, branch text, us_branch text,
  generation integer, position jsonb, size numeric, place text, summary text,
  public_visibility family_visibility NOT NULL DEFAULT 'public',
  version integer NOT NULL DEFAULT 1, deleted_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS family_sources (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), legacy_id text UNIQUE,
  title text NOT NULL, url text, citation text, visibility family_visibility NOT NULL DEFAULT 'public',
  version integer NOT NULL DEFAULT 1, deleted_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS family_facts (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), person_id uuid NOT NULL REFERENCES family_people(id),
  legacy_id text UNIQUE, fact_type text, event_date text, text text NOT NULL,
  proof family_proof, source_label text, source_url text, visibility family_visibility NOT NULL DEFAULT 'public',
  source_id uuid REFERENCES family_sources(id), version integer NOT NULL DEFAULT 1,
  deleted_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS family_relationships (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), legacy_id text UNIQUE,
  source_person_id uuid NOT NULL REFERENCES family_people(id), target_person_id uuid NOT NULL REFERENCES family_people(id),
  relationship_type text NOT NULL, proof family_proof, note text, visibility family_visibility NOT NULL DEFAULT 'public',
  version integer NOT NULL DEFAULT 1, deleted_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (source_person_id <> target_person_id)
);

CREATE TABLE IF NOT EXISTS family_media (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), legacy_id text UNIQUE, storage_key text NOT NULL,
  media_category text NOT NULL CHECK (media_category IN ('ordinary_photo', 'evidence', 'document', 'portrait')),
  mime_type text, sha256 text, title text, caption text,
  visibility family_visibility NOT NULL DEFAULT 'public', requires_membership boolean NOT NULL DEFAULT false,
  version integer NOT NULL DEFAULT 1, deleted_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS family_media_links (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), media_id uuid NOT NULL REFERENCES family_media(id), person_id uuid REFERENCES family_people(id), fact_id uuid REFERENCES family_facts(id),
  link_type text NOT NULL DEFAULT 'related', sort_order integer NOT NULL DEFAULT 0,
  CHECK (person_id IS NOT NULL OR fact_id IS NOT NULL), UNIQUE (media_id, person_id, fact_id)
);

CREATE TABLE IF NOT EXISTS family_person_media (
  person_id uuid NOT NULL REFERENCES family_people(id), media_id uuid NOT NULL REFERENCES family_media(id),
  relation_type text NOT NULL DEFAULT 'related', sort_order integer NOT NULL DEFAULT 0,
  PRIMARY KEY (person_id, media_id)
);

CREATE TABLE IF NOT EXISTS family_cities (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), legacy_id text UNIQUE, name text NOT NULL, latitude numeric NOT NULL, longitude numeric NOT NULL, region text, visibility family_visibility NOT NULL DEFAULT 'public');
CREATE TABLE IF NOT EXISTS family_migration_timelines (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), legacy_id text NOT NULL UNIQUE, person_id uuid NOT NULL REFERENCES family_people(id), birth_year integer, death_year integer, visibility family_visibility NOT NULL DEFAULT 'public');
CREATE TABLE IF NOT EXISTS family_migration_stops (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), timeline_id uuid NOT NULL REFERENCES family_migration_timelines(id) ON DELETE CASCADE, year integer NOT NULL, city_id uuid NOT NULL REFERENCES family_cities(id), note text);
CREATE TABLE IF NOT EXISTS family_timeline_events (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), legacy_id text UNIQUE, event_year integer, event_date date, title text NOT NULL, description text, city_id uuid REFERENCES family_cities(id), proof family_proof NOT NULL DEFAULT 'logic', visibility family_visibility NOT NULL DEFAULT 'public', sort_order integer NOT NULL DEFAULT 0, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now());

CREATE TABLE IF NOT EXISTS family_memberships (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), erman_user_id uuid NOT NULL UNIQUE, email_snapshot text,
  status family_membership_status NOT NULL DEFAULT 'invited', role family_role NOT NULL DEFAULT 'family_viewer',
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS family_invitations (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), email text NOT NULL, erman_user_id uuid, role family_role NOT NULL, token_hash text NOT NULL UNIQUE, invited_by uuid NOT NULL, expires_at timestamptz NOT NULL, accepted_at timestamptz, revoked_at timestamptz, created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS family_membership_scopes (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), membership_id uuid NOT NULL REFERENCES family_memberships(id), scope_type text NOT NULL, scope_id uuid NOT NULL, permission text NOT NULL, created_by uuid NOT NULL, created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS family_audit_log (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), actor_erman_user_id uuid, actor_role family_role, action text NOT NULL, entity_type text NOT NULL, entity_id uuid, before_json jsonb, after_json jsonb, request_id text, ip_hash text, user_agent_hash text, created_at timestamptz NOT NULL DEFAULT now());

CREATE INDEX IF NOT EXISTS family_people_visibility_idx ON family_people(public_visibility) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS family_media_visibility_idx ON family_media(visibility) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS family_facts_person_idx ON family_facts(person_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS family_relationships_source_idx ON family_relationships(source_person_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS family_relationships_target_idx ON family_relationships(target_person_id) WHERE deleted_at IS NULL;

COMMIT;