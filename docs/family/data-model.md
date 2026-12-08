# Family Atlas — модель данных

Статус: проектная спецификация перед созданием первой Family migration.

Целевой проект: `family.erman.ai`.

Исходный snapshot:

```text
D:\Cursor Project\Erman Ai NEW\FAMILY
```

## 1. Цели и границы

Family Atlas должен хранить в управляемом виде данные, которые сейчас находятся в статических JavaScript-файлах:

- люди и их альтернативные имена;
- брачные, родительские, sibling и uncle-связи;
- доказательства и уровень уверенности связи/факта;
- биографические факты;
- источники и ссылки на архивы;
- фотографии, сканы, портреты и подписи к ним;
- семейные ветви и поколения;
- города, координаты и исторические перемещения;
- глобальные события временной шкалы;
- визуальные настройки, необходимые для сохранения текущего 3D/2D атласа;
- семейные пользователи, приглашения, роли и аудит изменений.

Модель не должна смешивать:

1. **генеалогические данные** — люди, связи, факты, источники;
2. **приватность** — кто может видеть запись;
3. **доказательность** — насколько запись подтверждена;
4. **локализацию** — язык отображения;
5. **presentation metadata** — позиция узла, цвет ветви, настройки визуализации.

## 2. Взаимодействие с Erman AI

### 2.1. Источник идентичности

Основная таблица пользователей остаётся в базе Erman AI:

```text
erman.ai database
  users(id, email, password_hash, global_role, locale, is_blocked, ...)
```

Family database не создаёт копию пароля или полноценного пользователя.

В Family хранится только внешний идентификатор пользователя Erman AI:

```text
family_memberships.erman_user_id
family_invitations.erman_user_id
family_audit_log.actor_erman_user_id
```

Это логическая ссылка, а не PostgreSQL foreign key между двумя базами. Family backend не получает прямой доступ к основной PostgreSQL и не выполняет SQL к таблице `users`.

### 2.2. Что Family получает через SSO/API

Минимальный user identity payload:

```json
{
  "user_id": "uuid",
  "email": "member@example.com",
  "locale": "en",
  "global_role": "user",
  "account_status": "active"
}
```

Family использует его для:

- создания/поиска `family_memberships`;
- проверки глобального статуса аккаунта;
- определения предпочтительного языка;
- записи автора действия в audit log.

Family не импортирует в свою БД пароль, billing, subscriptions, tool runs, LLM history или другие коммерческие данные Erman AI.

### 2.3. Независимость проектных данных

```text
Erman AI database                 Family database
------------------                ----------------
users                             family_memberships
tool_runs                         family_people
usage_log                         family_relationships
plans/subscriptions               family_facts
api_keys                          family_sources
project_inquiries                 family_media
                                  family_migrations
```

Пользователь общий, но проектные данные не общие.

Если в будущем понадобится передача данных между проектами, она реализуется отдельным versioned API с явным permission check, а не общим доступом к таблицам.

## 3. Идентификаторы и правила имён

### 3.1. Основные ключи

- Внутренний primary key: UUID `gen_random_uuid()`.
- Внешние ссылки Family: UUID.
- Legacy key из статического проекта: строковое поле `legacy_id`.
- `legacy_id` сохраняется неизменным для людей, связей, scans и городов, если он существует в source snapshot.

Пример:

```text
family_people.id        = 550e8400-e29b-41d4-a716-446655440000
family_people.legacy_id = hillel
```

`legacy_id` нужен для повторного импорта и никогда не должен использоваться как единственный внутренний foreign key.

### 3.2. Имена таблиц и полей

- все таблицы Family имеют префикс `family_`;
- snake_case;
- timestamps — `timestamptz` в UTC;
- даты событий без времени — `date`, если точность позволяет;
- неизвестная дата — `NULL`, а не искусственная дата;
- диапазон/приблизительность хранится отдельно от нормализованной даты;
- текстовые поля не должны кодировать permissions или proof в свободном тексте.

## 4. Enum-справочники

На уровне PostgreSQL использовать CHECK constraints или отдельные reference tables. Для MVP предпочтительны CHECK constraints, чтобы значения были видны в миграциях.

### 4.1. Visibility

```text
public      — доступно публичному посетителю, если public mode включён
family      — только активным членам семьи
restricted  — только разрешённым membership/user/group
private     — только family_admin и явно назначенным администраторам
```

Правило по умолчанию:

- люди, биографии, обычные факты, родственные связи, ветви, поколения, города, маршруты миграций и timeline events — `public`;
- новые генеалогические записи — `public`, если они не содержат отдельного закрытого персонального или семейного материала;
- фотографии людей, портреты и обычные семейные фотографии — `public`, даже если в legacy-проекте они находились в разделе `SCANS`;
- архивные документы, свидетельства, манифесты, завещания, паспорта, документальные изображения и пояснения к ним — `family`;
- данные о живых людях — не `public` без явного подтверждения администратора;
- private/restricted записи не должны возвращаться в API пользователю без permission.

### 4.2. Proof / доказательность

Значения сохраняют семантику исходного проекта:

```text
doc    — документально подтверждено
logic  — логически выведено из нескольких признаков
hypo   — гипотеза/предположение
```

Proof не определяет visibility. Документальный факт может быть закрытым, а гипотеза может быть видимой членам семьи.

### 4.3. Relationship type

```text
parent       — родитель → ребёнок
spouse       — супруги
sibling      — братья/сёстры
uncle        — дядя/тётя ↔ племянник/племянница
hypothesis   — legacy display type для гипотетической связи
```

`hypothesis` — допустимый legacy type, но в новой админке предпочтительно хранить реальный тип связи отдельно (`parent`, `spouse`, `uncle` и т.д.) и `proof=hypo`. Импортёр не должен терять исходное значение; для этого используется `legacy_type`.

## 5. Сущности и таблицы

### 5.1. `family_people`

Одна запись — один человек или один явно обозначенный placeholder из исходного дерева.

```text
id                  uuid PK
legacy_id           text UNIQUE NOT NULL
display_name        text NOT NULL              -- fallback/canonical name
short_name          text NULL
birth_date          date NULL
birth_date_text     text NULL                  -- исходная неопределённость
death_date          date NULL
death_date_text     text NULL
is_living           boolean NULL
sex                 text NULL
primary_branch_id   uuid NULL FK family_branches
proof               text NOT NULL DEFAULT 'hypo'
visibility          text NOT NULL DEFAULT 'public'
avatar_media_id     uuid NULL FK family_media
summary             text NULL                  -- fallback summary
legacy_years        text NULL
legacy_place        text NULL
legacy_gen          integer NULL
legacy_position     jsonb NULL                 -- [x, y, z], presentation only
legacy_size         numeric NULL
created_by          uuid NULL                  -- external Erman user id
updated_by          uuid NULL
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
deleted_at          timestamptz NULL
```

Правила:

- placeholder вроде `mother_erman` не удалять автоматически;
- отсутствие точной даты не заменять оценочной датой;
- `legacy_years` сохранять для forensic/reconciliation, даже если появились normalized dates;
- `legacy_position` не является генеалогическим фактом;
- `avatar_media_id` — удобная ссылка на главное изображение, но все медиа хранятся в `family_media`.

### 5.2. `family_person_names`

Нужна для maiden names, aliases, transliterations и исторических вариантов.

```text
id                  uuid PK
person_id           uuid NOT NULL FK family_people
name_type           text NOT NULL  -- legal, maiden, alias, transliteration, hebrew, legacy
name_text           text NOT NULL
language_code       text NULL       -- en, ru, yi, he и т.д.
is_primary          boolean NOT NULL DEFAULT false
proof               text NOT NULL DEFAULT 'logic'
visibility          text NOT NULL DEFAULT 'public'
source_id           uuid NULL FK family_sources
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
```

Русское/английское отображение имени в интерфейсе не заменяет отдельные исторические имена.

### 5.3. `family_people_translations`

Переводы содержательной карточки человека, не UI messages.

```text
id                  uuid PK
person_id           uuid NOT NULL FK family_people
locale              text NOT NULL
display_name        text NULL
short_name          text NULL
summary             text NULL
place_display       text NULL
years_display       text NULL
translation_status  text NOT NULL DEFAULT 'draft' -- draft, reviewed, approved
translated_by       uuid NULL
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
UNIQUE(person_id, locale)
```

Обязательный locale MVP: `en`. `ru` добавляется вторым. English должен быть полным fallback.

### 5.4. `family_branches`

Семейные линии и визуальные branch groups.

```text
id                  uuid PK
legacy_key          text UNIQUE NULL
sort_order          integer NOT NULL DEFAULT 0
color_hex           text NULL
is_active           boolean NOT NULL DEFAULT true
visibility          text NOT NULL DEFAULT 'public'
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
```

Примеры legacy keys: `erman`, `khersonsky`, `massell`, `modern`.

Название и описание ветви хранятся в `family_branch_translations`:

```text
branch_id           uuid FK family_branches
locale              text
label               text
description         text NULL
UNIQUE(branch_id, locale)
```

Отдельно можно хранить `family_lineages` для биологической/исторической линии, если визуальная branch palette перестанет совпадать с родословной линией.

### 5.5. `family_generations`

```text
id                  uuid PK
legacy_level        integer UNIQUE NULL
sort_order          integer NOT NULL
label_fallback      text NOT NULL
year_start          integer NULL
year_end            integer NULL
position_y          numeric NULL
visibility          text NOT NULL DEFAULT 'family'
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
```

Переводы — `family_generation_translations`.

`legacy_gen` человека может ссылаться на `legacy_level`, но конкретное поколение не должно вычисляться только по году рождения: исходный атлас использует исследовательскую группировку.

### 5.6. `family_relationships`

Связь между двумя людьми.

```text
id                  uuid PK
legacy_id           text UNIQUE NULL
source_person_id    uuid NOT NULL FK family_people
target_person_id    uuid NOT NULL FK family_people
relationship_type   text NOT NULL
legacy_type         text NULL
proof               text NOT NULL DEFAULT 'hypo'
visibility          text NOT NULL DEFAULT 'family'
note_fallback       text NULL
is_directed         boolean NOT NULL DEFAULT true
created_by          uuid NULL
updated_by          uuid NULL
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
deleted_at          timestamptz NULL
```

Правила:

- `source_person_id != target_person_id`;
- parent — directed source=parent, target=child;
- spouse/sibling — логически симметричные, но в БД хранятся один раз в canonical order;
- не создавать обратную дублирующую связь для spouse/sibling;
- duplicate check — `(source_person_id, target_person_id, relationship_type)`;
- legacy order сохраняется в `legacy_id`/import manifest;
- note может быть локализован через `family_relationship_translations`.

Таблица переводов:

```text
relationship_id    uuid FK family_relationships
locale             text
note               text
UNIQUE(relationship_id, locale)
```

### 5.7. `family_facts`

Каждый факт — отдельное утверждение, а не большой неструктурированный массив внутри person.

```text
id                  uuid PK
person_id           uuid NOT NULL FK family_people
fact_type           text NOT NULL
event_date          date NULL
date_start          date NULL
date_end            date NULL
date_text           text NULL
place_id            uuid NULL FK family_places
proof               text NOT NULL DEFAULT 'hypo'
visibility          text NOT NULL DEFAULT 'family'
source_id           uuid NULL FK family_sources
source_label        text NULL
text_fallback       text NOT NULL
sort_order          integer NOT NULL DEFAULT 0
created_by          uuid NULL
updated_by          uuid NULL
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
deleted_at          timestamptz NULL
```

`fact_type` минимум:

```text
birth
death
marriage
residence
migration
occupation
education
military
religion
burial
document
photo_attribution
research_note
other
```

Перевод текста факта — `family_fact_translations(fact_id, locale, text, translation_status, ...)`.

Legacy `NODES[].facts[]` импортируется в эту таблицу; исходные `date`, `type`, `text`, `sourceLabel`, `sourceUrl` не теряются.

### 5.8. `family_sources`

Источник может подтверждать несколько фактов, связей или media objects.

```text
id                  uuid PK
legacy_id           text UNIQUE NULL
source_type         text NOT NULL -- archive, certificate, census, grave, photo, website, family_archive, other
title_fallback      text NOT NULL
url                 text NULL
archive_identifier  text NULL
publisher           text NULL
source_date         date NULL
accessed_at         timestamptz NULL
copyright_note      text NULL
proof               text NOT NULL DEFAULT 'doc'
visibility          text NOT NULL DEFAULT 'family'
created_by          uuid NULL
updated_by          uuid NULL
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
```

Переводы — `family_source_translations`.

Для связи many-to-many использовать:

```text
family_fact_sources(fact_id, source_id)
family_relationship_sources(relationship_id, source_id)
family_media_sources(media_id, source_id)
```

`source_label` из legacy сохранять как display snapshot даже после нормализации источника.

### 5.9. `family_media`

Метаданные файла; бинарные данные не хранятся в PostgreSQL.

```text
id                  uuid PK
legacy_id           text UNIQUE NULL
storage_key         text UNIQUE NOT NULL
original_filename   text NULL
media_type          text NOT NULL -- photo, scan, portrait, grave, document, other
mime_type           text NOT NULL
byte_size           bigint NOT NULL
sha256              text NOT NULL
width               integer NULL
height              integer NULL
person_id           uuid NULL FK family_people
visibility          text NOT NULL DEFAULT 'family'
proof               text NOT NULL DEFAULT 'doc'
title_fallback      text NULL
caption_fallback    text NULL
thumbnail_key       text NULL
uploaded_by         uuid NULL
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
deleted_at          timestamptz NULL
```

Бинарные файлы находятся в отдельном Family media volume/object storage. `storage_key` не должен строиться только из исходного имени файла.

Переводы title/caption — `family_media_translations`.

В legacy `SCANS` запись с `file`, `title`, `caption` становится media object, а связь с людьми — отдельными строками `family_person_media`:

```text
family_person_media(person_id, media_id, relation_type, sort_order)
```

Это позволяет одному снимку относиться к нескольким родственникам.

### 5.10. `family_places`

Нормализованные города и места для facts и migration stops.

```text
id                  uuid PK
legacy_key          text UNIQUE NULL
name_fallback       text NOT NULL
country_code        text NULL
region_code         text NULL
latitude            numeric(9,6) NULL
longitude           numeric(9,6) NULL
historical_name     text NULL
visibility          text NOT NULL DEFAULT 'family'
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
```

Legacy `chrono.js CITIES` импортируется сюда. Координаты — presentation/map data и должны быть проверяемыми отдельно от утверждения о проживании.

### 5.11. `family_migrations`

Одна запись — один период/остановка проживания или перемещения человека.

```text
id                  uuid PK
legacy_id           text UNIQUE NULL
person_id           uuid NOT NULL FK family_people
place_id            uuid NOT NULL FK family_places
year_start          integer NULL
year_end            integer NULL
event_date          date NULL
note_fallback       text NULL
movement_type       text NOT NULL -- birth, residence, move, travel, return, death_place, burial_place, inferred
proof               text NOT NULL DEFAULT 'logic'
visibility          text NOT NULL DEFAULT 'family'
sort_order          integer NOT NULL DEFAULT 0
source_id           uuid NULL FK family_sources
created_by          uuid NULL
updated_by          uuid NULL
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
```

Переводы — `family_migration_translations`.

Одна и та же дата не должна автоматически означать миграцию: `movement_type` и `proof` обязательны.

### 5.12. `family_timeline_events`

Глобальные события, отображаемые на chrono timeline.

```text
id                  uuid PK
legacy_id           text UNIQUE NULL
event_year          integer NULL
event_date          date NULL
title_fallback      text NOT NULL
description_fallback text NULL
place_id            uuid NULL FK family_places
proof               text NOT NULL DEFAULT 'logic'
visibility          text NOT NULL DEFAULT 'family'
sort_order          integer NOT NULL DEFAULT 0
source_id           uuid NULL FK family_sources
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
```

Переводы — `family_timeline_event_translations`.

## 6. Family access и membership

### 6.1. `family_memberships`

```text
id                  uuid PK
erman_user_id       uuid NOT NULL
email_snapshot      text NULL
role                text NOT NULL
status              text NOT NULL DEFAULT 'invited'
locale_override     text NULL
invited_by          uuid NULL
joined_at           timestamptz NULL
last_seen_at        timestamptz NULL
created_at          timestamptz NOT NULL
updated_at          timestamptz NOT NULL
```

Ограничения:

- один active membership на `erman_user_id`;
- email snapshot не является источником идентичности;
- при изменении email в Erman AI Family обновляет snapshot при следующем SSO;
- `status`: `invited`, `active`, `suspended`, `revoked`;
- роль: `family_viewer`, `family_member`, `family_editor`, `family_admin`.

### 6.2. `family_invitations`

```text
id                  uuid PK
email               text NOT NULL
erman_user_id       uuid NULL
role                text NOT NULL
token_hash          text NOT NULL UNIQUE
invited_by          uuid NOT NULL
expires_at          timestamptz NOT NULL
accepted_at         timestamptz NULL
revoked_at          timestamptz NULL
created_at          timestamptz NOT NULL
```

Приглашение не хранит открытый токен. Ссылки одноразовые и короткоживущие.

### 6.3. `family_membership_scopes`

Нужна для `restricted` доступа.

```text
id                  uuid PK
membership_id       uuid NOT NULL FK family_memberships
scope_type          text NOT NULL -- person, media, branch, fact, source
scope_id            uuid NOT NULL
permission          text NOT NULL -- view, edit, download
created_by          uuid NOT NULL
created_at          timestamptz NOT NULL
```

Для MVP family_admin может управлять scope, но каждый grant/revoke пишется в audit log.

## 7. Audit и versioning

### 7.1. `family_audit_log`

```text
id                  uuid PK
actor_erman_user_id uuid NULL
actor_role          text NULL
action              text NOT NULL -- create, update, delete, restore, grant, revoke, login, download
entity_type         text NOT NULL
entity_id           uuid NULL
before_json         jsonb NULL
after_json          jsonb NULL
request_id          text NULL
ip_hash             text NULL
user_agent_hash     text NULL
created_at          timestamptz NOT NULL
```

Не записывать пароли, session secrets, открытые invitation tokens или избыточные чувствительные данные в audit JSON.

### 7.2. Optimistic concurrency

Каждый update должен использовать `updated_at` или integer `version`:

```sql
UPDATE family_people
SET summary = $1,
    version = version + 1,
    updated_at = now()
WHERE id = $2
  AND version = $3;
```

При `0 rows affected` возвращать конфликт версии, а не молча затирать изменения другого редактора.

### 7.3. Soft delete

Soft delete использовать для people, relationships, facts, media и sources. Hard delete допустим только для технических временных данных и по отдельной admin-команде.

## 8. Presentation metadata

Текущий snapshot содержит данные, необходимые только для визуализации:

- `pos: [x, y, z]`;
- `size`;
- branch palette/color;
- generation `y`;
- US branch labels;
- edge dashed/color.

Правило:

- смысловые данные хранятся нормализованно;
- сохранённая ручная позиция может лежать в `family_person_layouts`;
- цвет ветви хранится в branch;
- dashed edge вычисляется из proof/type;
- `size` может быть presentation override, но не должен использоваться как proof/importance без отдельного поля.

`family_person_layouts`:

```text
id                  uuid PK
person_id           uuid UNIQUE FK family_people
view_name           text NOT NULL -- 3d, 2d
position_x          numeric NULL
position_y          numeric NULL
position_z          numeric NULL
size_override       numeric NULL
is_locked           boolean NOT NULL DEFAULT false
updated_by          uuid NULL
updated_at          timestamptz NOT NULL
```

## 9. Legacy import mapping

### 9.1. `data.js`

```text
NODES[]
  id             → family_people.legacy_id
  name           → family_people.display_name / people translations
  shortName      → family_people.short_name
  years          → legacy_years; normalized dates only when reliable
  branch         → family_branches.legacy_key
  gen            → family_generations.legacy_level
  pos            → family_person_layouts(view=3d)
  size           → family_people.legacy_size or layout override
  place          → legacy_place; normalized facts/migration after validation
  proof          → family_people.proof
  avatar         → family_media + avatar_media_id
  summary        → family_people.summary / translations
  facts[]        → family_facts + fact sources + translations
  scans[]        → family_person_media

EDGES[]
  source         → family_relationships.source_person_id via legacy_id
  target         → family_relationships.target_person_id via legacy_id
  type           → relationship_type/legacy_type
  proof          → family_relationships.proof
  note           → relationship note translations/fallback

SCANS{}
  file           → family_media.storage import source
  title          → family_media.title_fallback/translations
  caption        → family_media.caption_fallback/translations

LIFE_META{}
  birth/death    → normalized person dates only with date precision metadata
  sex            → family_people.sex
```

### 9.2. `chrono.js`

```text
CITIES{}              → family_places
CURATED_TIMELINES{}   → family_migrations
GLOBAL_MILESTONES[]   → family_timeline_events
```

`matchCityKey()` и автоматические оценки годов не являются достаточным доказательством для production. Если значение было вычислено fallback-логикой, importer ставит `proof=logic`/`hypo` и создаёт warning в import report.

## 10. Import validation и reconciliation

Importer обязан генерировать machine-readable и human-readable report.

### 10.1. До записи

Проверить:

- уникальность всех legacy IDs;
- наличие source/target для каждой EDGES записи;
- отсутствие self-relation;
- корректность relationship types/proof values;
- отсутствие ссылок `NODES[].scans[]` на неизвестные SCANS;
- наличие всех media files;
- отсутствие duplicate source URLs без явного merge;
- валидность координат;
- year/date ranges;
- наличие branch/generation keys;
- корректность `LIFE_META` IDs.

Любая ошибка integrity останавливает транзакционный import. Warnings не останавливают импорт, но сохраняются.

### 10.2. Counts

Ранее в проектном плане было зафиксировано ориентировочное значение `114` people и `198` relationships. Текущий синтаксический анализ snapshot показывает `198` EDGES и больше объектных блоков в NODES, поскольку в source могут присутствовать placeholders/особые блоки и простой regex-count не равен итоговому числу валидных person records.

Поэтому production acceptance использует не слепо заданное число, а reconciliation report:

```text
source NODES parsed
  = valid unique person records
  + documented placeholders
  + rejected records (must be zero or explained)

source EDGES parsed = 198 expected unless source snapshot changes
```

Перед production нужно получить подписанный/утверждённый report с точными итоговыми counts. Нельзя silently drop records ради достижения числа 114.

### 10.3. Идемпотентность

Повторный import того же snapshot:

- не создаёт новых людей/связей/media;
- обновляет только изменившиеся source fields;
- не удаляет отсутствующие записи без `--allow-delete`;
- сохраняет audit/import report;
- использует `legacy_id` и content hashes.

## 11. Индексы и производительность

Обязательные индексы:

```text
family_people(legacy_id)
family_people(visibility, deleted_at)
family_people_translations(person_id, locale)
family_relationships(source_person_id)
family_relationships(target_person_id)
family_relationships(relationship_type, proof)
family_facts(person_id, sort_order)
family_facts(visibility, proof)
family_sources(legacy_id)
family_media(sha256)
family_media(person_id)
family_media(visibility, deleted_at)
family_places(legacy_key)
family_migrations(person_id, year_start)
family_timeline_events(event_year)
family_memberships(erman_user_id, status)
family_invitations(email, expires_at)
family_audit_log(entity_type, entity_id, created_at)
```

Для поиска людей — PostgreSQL `pg_trgm` или сначала case-insensitive prefix search. Не отдавать поиск по private records.

## 12. Транзакции и API ownership

Family backend владеет только Family tables и Family media storage.

Основные API группы:

```text
GET    /api/v1/family/people
GET    /api/v1/family/people/:id
POST   /api/v1/family/people
PATCH  /api/v1/family/people/:id

GET    /api/v1/family/relationships
POST   /api/v1/family/relationships
PATCH  /api/v1/family/relationships/:id

GET    /api/v1/family/facts
POST   /api/v1/family/facts
PATCH  /api/v1/family/facts/:id

GET    /api/v1/family/media/:id
POST   /api/v1/family/media

GET    /api/v1/family/migrations
GET    /api/v1/family/timeline

GET    /api/v1/family/members
POST   /api/v1/family/members/invitations
PATCH  /api/v1/family/members/:id
GET    /api/v1/family/audit
```

Каждый write endpoint:

1. проверяет Family session;
2. проверяет membership status;
3. проверяет role/scope;
4. валидирует payload;
5. выполняет параметризованный SQL;
6. пишет audit event в той же транзакции, где возможно;
7. возвращает локализованный representation.

## 13. Backup/restore implications

Family backup состоит из:

1. PostgreSQL dump;
2. media volume/object storage;
3. import manifests и reconciliation reports;
4. release commit/image tag;
5. encrypted secret recovery metadata вне Git.

Восстановление должно проверять:

- количество people/relationships/facts/media;
- доступность нескольких original и thumbnail файлов;
- корректность memberships без выдачи доступа заблокированным пользователям;
- прохождение Family health endpoint;
- независимость основной базы Erman AI.

## 14. Что намеренно не включается в первую migration

Не добавлять на первом этапе:

- billing/subscriptions Family;
- копию `users`;
- прямые foreign keys в основную БД;
- полноценную event sourcing систему;
- автоматическое публичное SEO-представление живых людей;
- удаление legacy snapshot;
- hard delete пользовательских/генеалогических данных;
- объединение Family и Erman AI migrations.

## 15. Решения перед написанием SQL migrations

Перед первой migration нужно утвердить технически:

1. отдельный `family-postgres` container/database или отдельная database внутри PostgreSQL-контейнера Erman AI;
2. точный формат UUID и PostgreSQL extensions;
3. media backend: Docker volume или MinIO;
4. точный SSO contract;
5. доступ public mode и необходимость публичной версии atlas;
6. список живых людей, для которых default visibility должен быть `private`/`restricted`;
7. итоговый reconciliation report исходного `data.js`.

До фиксации этих решений нельзя создавать production migration, импортировать данные на production или подключать `family.erman.ai` к боевому Nginx.