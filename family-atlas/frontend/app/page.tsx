"use client";

import { useEffect, useMemo, useState } from "react";
import dynamic from "next/dynamic";
import styles from "./page.module.css";

const AtlasScene = dynamic(() => import("./AtlasScene"), { ssr: false });

const views = ["3D-карта", "2D-дерево", "Глобус и время"];
const filters = ["Все фамилии", "Эрман", "Массель", "Детройт", "Современная ветвь"];

type Person = { id: string; legacyId: string; name?: string; shortName?: string; years?: string; summary?: string; generation?: number; size?: number; branch?: string; usBranch?: string; position?: number[]; place?: string; mediaCount?: number; visibility?: string };
type Relationship = { id: string; sourcePersonId: string; targetPersonId: string; type: string; proof?: string; note?: string };
type Fact = { id: string; personId: string; text: string; type?: string; proof?: string };
type Migration = { id: string; personId: string; stops: { year: number; city: string; note?: string }[] };
type TimelineEvent = { id: string; title: string; eventYear?: number; eventDate?: string; city?: string; proof: string };
type Media = { id: string; legacyId?: string; mediaCategory: string; mimeType?: string; title?: string; caption?: string; visibility: string; requiresMembership: boolean };
type ApiResponse<T> = { items?: T[] };

export default function FamilyAtlasPage() {
  const [view, setView] = useState(views[0]);
  const [selected, setSelected] = useState("Самуил (Шмуль) Эрман");
  const [search, setSearch] = useState("");
  const [proofFilter, setProofFilter] = useState("all");
  const [activeTab, setActiveTab] = useState("facts");
  const [dossierOpen, setDossierOpen] = useState(true);
  const [focusBranch, setFocusBranch] = useState(false);
  const [showLabels, setShowLabels] = useState(true);
  const [autoRotate, setAutoRotate] = useState(false);
  const [sideView, setSideView] = useState(false);
  const [activeEdgeTypes, setActiveEdgeTypes] = useState(["parent", "spouse", "sibling", "uncle", "hypothesis"]);
  const [hoveredId, setHoveredId] = useState<string | null>(null);
  const [hoveredEdge, setHoveredEdge] = useState<Relationship | null>(null);
  const [people, setPeople] = useState<Person[]>([]);
  const [relationships, setRelationships] = useState<Relationship[]>([]);
  const [facts, setFacts] = useState<Fact[]>([]);
  const [migrations, setMigrations] = useState<Migration[]>([]);
  const [timeline, setTimeline] = useState<TimelineEvent[]>([]);
  const [media, setMedia] = useState<Media[]>([]);
  const [apiState, setApiState] = useState("Загрузка данных…");
  const [sessionState, setSessionState] = useState("Проверка доступа…");

  useEffect(() => {
    let cancelled = false;
    Promise.all(["people?limit=114", "relationships", "facts", "migrations", "timeline?limit=200"].map(async (path) => {
      const response = await fetch(`/api/family/${path}`, { cache: "no-store" });
      if (!response.ok) throw new Error("Family API unavailable");
      return response.json() as Promise<ApiResponse<unknown>>;
    }))
      .then(([peopleData, relationshipsData, factsData, migrationsData, timelineData]) => {
        if (cancelled) return;
        setPeople((peopleData.items || []) as Person[]);
        setRelationships((relationshipsData.items || []) as Relationship[]);
        setFacts((factsData.items || []) as Fact[]);
        setMigrations((migrationsData.items || []) as Migration[]);
        setTimeline((timelineData.items || []) as TimelineEvent[]);
        setApiState(`${peopleData.items?.length || 0} человек · ${factsData.items?.length || 0} фактов · API подключён`);
      })
      .catch(() => {
        if (!cancelled) setApiState("Демонстрационные данные · API недоступен");
      });
    return () => { cancelled = true; };
  }, []);

  useEffect(() => {
    fetch("/api/family/auth/me", { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error("not authenticated");
        return response.json() as Promise<{ role: string }>;
      })
      .then((data) => setSessionState(`Доступ: ${data.role}`))
      .catch(() => setSessionState("Гостевой режим"));
  }, []);

  const selectedPerson = useMemo(
    () => people.find((person) => (person.name || person.shortName) === selected),
    [people, selected],
  );
  const selectedPersonId = selectedPerson?.id;
  const selectedFacts = facts.filter((fact) => fact.personId === selectedPersonId && (proofFilter === "all" || (proofFilter === "documentary" ? fact.proof === "doc" : fact.proof !== "doc")));
  const selectedMigration = migrations.find((migration) => migration.personId === selectedPersonId);
  const selectedConnections = relationships.filter((item) => item.sourcePersonId === selectedPersonId || item.targetPersonId === selectedPersonId);
  useEffect(() => {
    if (!selectedPersonId) return;
    fetch(`/api/family/people/${selectedPersonId}/media`, { credentials: "include", cache: "no-store" })
      .then((response) => response.ok ? response.json() as Promise<ApiResponse<Media>> : { items: [] })
      .then((data) => setMedia(data.items || []))
      .catch(() => setMedia([]));
  }, [selectedPersonId]);
  const searchResults = search.trim() ? people.filter((person) => `${person.name || ""} ${person.shortName || ""}`.toLowerCase().includes(search.trim().toLowerCase())).slice(0, 8) : [];
  const selectPerson = (person: Person) => {
    setSelected(person.name || person.shortName || person.legacyId);
    setDossierOpen(true);
    setSearch("");
  };
  const scenePeople = useMemo(() => people.slice(0, 114).map((person) => ({
    id: person.id,
    label: person.name || person.shortName || person.legacyId,
    generation: person.generation,
    branch: person.branch,
    usBranch: person.usBranch,
    position: person.position,
    years: person.years,
    place: person.place,
    mediaCount: person.mediaCount,
    size: person.size,
    color: undefined,
  })), [people]);

  const focusedIds = useMemo(() => {
    if (!focusBranch || !selectedPersonId) return null;
    const result = new Set([selectedPersonId]);
    const queue = [selectedPersonId];
    while (queue.length) {
      const current = queue.shift()!;
      relationships.forEach((edge) => {
        const isParentChain = edge.type === "parent" || edge.type === "spouse" || edge.type === "sibling";
        if (!isParentChain) return;
        if (edge.sourcePersonId !== current && edge.targetPersonId !== current) return;
        const other = edge.sourcePersonId === current ? edge.targetPersonId : edge.sourcePersonId;
        if (!result.has(other)) { result.add(other); if (edge.type !== "sibling" || result.size < 40) queue.push(other); }
      });
    }
    return [...result];
  }, [focusBranch, relationships, selectedPersonId]);
  const sceneState = { showLabels, autoRotate, sideView, activeEdgeTypes, focusedIds, hoveredId };
  const toggleEdge = (type: string) => setActiveEdgeTypes((current) => current.includes(type) ? current.filter((item) => item !== type) : [...current, type]);

  return <main className={styles.app}>
    <header className={styles.header}><div><h1>Семья Эрман · 3D-атлас связей</h1><p>Бахмут · Харьков · Москва · Нью-Йорк · Детройт · Флорида</p><small>{apiState} · {sessionState}</small></div><div className={styles.toolbar}><div className={styles.searchWrap}><input value={search} onChange={(event) => setSearch(event.target.value)} placeholder="Поиск по карте..." aria-label="Search atlas" />{searchResults.length > 0 && <div className={styles.searchResults}>{searchResults.map((person) => <button key={person.id} onClick={() => selectPerson(person)}>{person.name || person.shortName || person.legacyId}</button>)}</div>}</div><a href="/auth/login">Войти через erman.ai</a>{views.map((item) => <button key={item} className={view === item ? styles.active : ""} onClick={() => setView(item)}>{item}</button>)}<button className={sideView ? styles.active : ""} onClick={() => setSideView((value) => !value)}>По поколениям</button><button className={autoRotate ? styles.active : ""} onClick={() => setAutoRotate((value) => !value)}>Вращение</button><button className={showLabels ? styles.active : ""} onClick={() => setShowLabels((value) => !value)}>Подписи</button><button onClick={() => { setView(views[0]); setFocusBranch(false); setSideView(false); setAutoRotate(false); }}>Общий вид</button></div></header>
    <aside className={styles.filters}><h2>Фильтры и связи <span>{people.length || 114} / 114</span></h2><label>Фильтр по фамилиям</label>{filters.map((item) => <button key={item} onClick={() => { if (item === "Все фамилии") { setFocusBranch(false); return; } const person = people.find((candidate) => `${candidate.name || ""} ${candidate.shortName || ""}`.toLowerCase().includes(item.replace("Современная ветвь", "").toLowerCase())); if (person) selectPerson(person); }}>{item}</button>)}<label>Доказательная база</label><button className={proofFilter === "all" ? styles.selected : ""} onClick={() => setProofFilter("all")}>Все факты</button><button className={proofFilter === "documentary" ? styles.selected : ""} onClick={() => setProofFilter("documentary")}>Документальные</button><button className={proofFilter === "logic" ? styles.selected : ""} onClick={() => setProofFilter("logic")}>Логика / гипотезы</button><label>Линии связей</label>{[["parent","Родитель → Ребёнок"],["spouse","Супруги"],["sibling","Братья / Сёстры"],["uncle","Дядя / тётя"],["hypothesis","Гипотеза"]].map(([type, label]) => <button key={type} className={activeEdgeTypes.includes(type) ? styles.selected : ""} onClick={() => toggleEdge(type)}>{label}</button>)}</aside>
    <section className={styles.canvas} aria-label={`${view} Family Atlas`}>{view === "3D-карта" && <AtlasScene people={scenePeople} edges={relationships} selectedId={selectedPersonId} state={sceneState} onSelect={(id) => { const person = people.find((item) => item.id === id); if (person) selectPerson(person); }} onHover={setHoveredId} onEdgeHover={(edge) => setHoveredEdge(edge as Relationship | null)} />}{view === "2D-дерево" && <div className={styles.treeView}><div>Гилель Эрман</div><span>↓</span><button onClick={() => setSelected("Самуил (Шмуль) Эрман")}>Самуил Эрман</button><span>→</span><button onClick={() => setSelected("София Эрман")}>София Эрман</button></div>}{view === "Глобус и время" && <div className={styles.globeView}><div className={styles.globe} /><p>Историческая география · {selectedMigration?.stops.length || 0} перемещений</p></div>}<div className={styles.viewLabel}>{hoveredEdge ? `${hoveredEdge.type}: ${hoveredEdge.note || "Связь"}` : hoveredId ? people.find((person) => person.id === hoveredId)?.name : focusBranch ? `Фокус: ${selected}` : view}</div></section>
    {dossierOpen && <aside className={styles.dossier}><button className={styles.close} onClick={() => { setDossierOpen(false); setSelected(""); setFocusBranch(false); setHoveredId(null); setHoveredEdge(null); }} aria-label="Закрыть dossier">×</button><div className={styles.badges}>Семья: Эрман · Документально</div><h2>{selected}</h2><p>{selectedPerson?.years || "1866 / фев. 1867 — 10.12.1945"}</p><p>Бахмут → Нью-Йорк → Детройт → Флорида</p><p className={styles.summary}>{selectedPerson?.summary || "Младший брат Гилеля Эрмана. Главный «мост» в США; основатель детройтской ветви."}</p><button className={styles.focus} onClick={() => setFocusBranch((value) => !value)}>{focusBranch ? "Сбросить фокус" : "Фокус на ветке"}</button><nav><button className={activeTab === "facts" ? styles.tab : ""} onClick={() => setActiveTab("facts")}>Факты ({selectedFacts.length})</button><button className={activeTab === "scans" ? styles.tab : ""} onClick={() => setActiveTab("scans")}>Сканы ({media.length})</button><button className={activeTab === "links" ? styles.tab : ""} onClick={() => setActiveTab("links")}>Связи ({selectedConnections.length})</button></nav><article>{activeTab === "facts" && <><b>Документально</b><h3>{selectedFacts[0]?.type || "Исторический факт"}</h3><p>{selectedFacts[0]?.text || "Факты и источники загружаются через Family API с серверной проверкой visibility."}</p></>}{activeTab === "scans" && <div className={styles.mediaGrid}>{media.length ? media.map((item) => <a key={item.id} href={`/api/family/media/${item.id}`} target="_blank" rel="noreferrer"><img src={`/api/family/media/${item.id}`} alt={item.title || item.legacyId || "Family media"} loading="lazy" /><span>{item.title || item.legacyId}</span></a>) : <p>Для выбранного человека media не найдено.</p>}</div>}{activeTab === "links" && <><b>Связи</b><p>{selectedConnections.length ? `${selectedConnections.length} связей загружено через Family API.` : "Связи для выбранного человека не найдены."}</p></>}{selectedMigration && <small>{selectedMigration.stops.length} исторических перемещений · {timeline.length} событий в timeline</small>}</article></aside>}
  </main>;
}