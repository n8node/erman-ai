"use client";

import { useEffect, useMemo, useState } from "react";
import styles from "./page.module.css";

const views = ["3D-карта", "2D-дерево", "Глобус и время"];
const filters = ["Все фамилии", "Эрман", "Массель", "Детройт", "Современная ветвь"];

type Person = { id: string; legacyId: string; name?: string; shortName?: string; years?: string; summary?: string };
type Relationship = { id: string; sourcePersonId: string; targetPersonId: string; type: string };
type Fact = { id: string; personId: string; text: string; type?: string; proof?: string };
type Migration = { id: string; personId: string; stops: { year: number; city: string; note?: string }[] };
type TimelineEvent = { id: string; title: string; eventYear?: number; eventDate?: string; city?: string; proof: string };
type ApiResponse<T> = { items?: T[] };

export default function FamilyAtlasPage() {
  const [view, setView] = useState(views[0]);
  const [selected, setSelected] = useState("Самуил (Шмуль) Эрман");
  const [people, setPeople] = useState<Person[]>([]);
  const [relationships, setRelationships] = useState<Relationship[]>([]);
  const [facts, setFacts] = useState<Fact[]>([]);
  const [migrations, setMigrations] = useState<Migration[]>([]);
  const [timeline, setTimeline] = useState<TimelineEvent[]>([]);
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
  const selectedFacts = facts.filter((fact) => fact.personId === selectedPersonId);
  const selectedMigration = migrations.find((migration) => migration.personId === selectedPersonId);
  const selectedConnections = relationships.filter((item) => item.sourcePersonId === selectedPersonId || item.targetPersonId === selectedPersonId);

  return <main className={styles.app}>
    <header className={styles.header}><div><h1>Семья Эрман · Family Atlas</h1><p>Бахмут · Харьков · Москва · Нью-Йорк · Детройт · Флорида</p><small>{apiState} · {sessionState}</small></div><div className={styles.toolbar}><input placeholder="Поиск по карте..." aria-label="Search atlas" /><a href="/auth/login">Войти через erman.ai</a>{views.map((item) => <button key={item} className={view === item ? styles.active : ""} onClick={() => setView(item)}>{item}</button>)}<button>Общий вид</button></div></header>
    <aside className={styles.filters}><h2>Фильтры и связи <span>{people.length || 114} / 114</span></h2><label>Фильтр по фамилиям</label>{filters.map((item) => <button key={item} onClick={() => setSelected(item)}>{item}</button>)}<label>Доказательная база</label><button>Все факты</button><button>Документальные</button><button>Логика / гипотезы</button><label>Линии связей</label><p>Родитель → Ребёнок<br />Супруги<br />Братья / Сёстры<br />Логическая / гипотетическая связь</p></aside>
    <section className={styles.canvas} aria-label={`${view} Family Atlas`}><div className={`${styles.orbit} ${styles.orbitOne}`} /><div className={`${styles.orbit} ${styles.orbitTwo}`} /><button className={styles.node} onClick={() => setSelected("Самуил (Шмуль) Эрман")}><strong>Самуил Эрман</strong><small>1866/67–1945 · ~79 лет</small></button><button className={`${styles.node} ${styles.nodeTwo}`} onClick={() => setSelected("София Эрман")}><strong>София Эрман</strong><small>1876–1973 · 97 лет</small></button><div className={styles.viewLabel}>{view}</div></section>
    <aside className={styles.dossier}><button className={styles.close}>×</button><div className={styles.badges}>Семья: Эрман · Документально</div><h2>{selected}</h2><p>{selectedPerson?.years || "1866 / фев. 1867 — 10.12.1945"}</p><p>Бахмут → Нью-Йорк → Детройт → Флорида</p><p className={styles.summary}>{selectedPerson?.summary || "Младший брат Гилеля Эрмана. Главный «мост» в США; основатель детройтской ветви."}</p><button className={styles.focus}>Фокус на ветке</button><nav><button className={styles.tab}>Факты ({selectedFacts.length})</button><button>Сканы (6)</button><button>Связи ({selectedConnections.length})</button></nav><article><b>Документально</b><h3>{selectedFacts[0]?.type || "Исторический факт"}</h3><p>{selectedFacts[0]?.text || "Факты и источники загружаются через Family API с серверной проверкой visibility."}</p>{selectedMigration && <small>{selectedMigration.stops.length} исторических перемещений · {timeline.length} событий в timeline</small>}</article></aside>
  </main>;
}