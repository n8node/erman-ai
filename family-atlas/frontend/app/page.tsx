"use client";

import { useState } from "react";
import styles from "./page.module.css";

const views = ["3D-карта", "2D-дерево", "Глобус и время"];
const filters = ["Все фамилии", "Эрман", "Массель", "Детройт", "Современная ветвь"];

export default function FamilyAtlasPage() {
  const [view, setView] = useState(views[0]);
  const [selected, setSelected] = useState("Самуил (Шмуль) Эрман");
  return <main className={styles.app}>
    <header className={styles.header}><div><h1>Семья Эрман · Family Atlas</h1><p>Бахмут · Харьков · Москва · Нью-Йорк · Детройт · Флорида</p></div><div className={styles.toolbar}><input placeholder="Поиск по карте..." aria-label="Search atlas" />{views.map((item) => <button key={item} className={view === item ? styles.active : ""} onClick={() => setView(item)}>{item}</button>)}<button>Общий вид</button></div></header>
    <aside className={styles.filters}><h2>Фильтры и связи <span>114 / 114</span></h2><label>Фильтр по фамилиям</label>{filters.map((item) => <button key={item} onClick={() => setSelected(item)}>{item}</button>)}<label>Доказательная база</label><button>Все факты</button><button>Документальные</button><button>Логика / гипотезы</button><label>Линии связей</label><p>Родитель → Ребёнок<br />Супруги<br />Братья / Сёстры<br />Логическая / гипотетическая связь</p></aside>
    <section className={styles.canvas} aria-label={`${view} Family Atlas`}><div className={`${styles.orbit} ${styles.orbitOne}`} /><div className={`${styles.orbit} ${styles.orbitTwo}`} /><button className={styles.node} onClick={() => setSelected("Самуил (Шмуль) Эрман")}><strong>Самуил Эрман</strong><small>1866/67–1945 · ~79 лет</small></button><button className={`${styles.node} ${styles.nodeTwo}`} onClick={() => setSelected("София Эрман")}><strong>София Эрман</strong><small>1876–1973 · 97 лет</small></button><div className={styles.viewLabel}>{view}</div></section>
    <aside className={styles.dossier}><button className={styles.close}>×</button><div className={styles.badges}>Семья: Эрман · Документально</div><h2>{selected}</h2><p>1866 / фев. 1867 — 10.12.1945</p><p>Бахмут → Нью-Йорк → Детройт → Флорида</p><p className={styles.summary}>Младший брат Гилеля Эрмана. Главный «мост» в США; основатель детройтской ветви.</p><button className={styles.focus}>Фокус на ветке</button><nav><button className={styles.tab}>Факты (4)</button><button>Сканы (6)</button><button>Связи (11)</button></nav><article><b>Документально</b><h3>Исторический факт</h3><p>Факты и источники будут загружаться через Family API с серверной проверкой visibility.</p></article></aside>
  </main>;
}