import type { AtlasEdge, AtlasPerson } from "./AtlasScene";

export type FamilyApiPerson = {
  id: string;
  legacyId?: string;
  name?: string;
  shortName?: string;
  years?: string;
  summary?: string;
  generation?: number;
  size?: number;
  branch?: string;
  usBranch?: string;
  position?: number[];
  place?: string;
  mediaCount?: number;
  country?: string;
  visibility?: string;
};

export type FamilyApiRelationship = {
  id: string;
  sourcePersonId: string;
  targetPersonId: string;
  type: string;
  proof?: string;
  note?: string;
};

export type ReferenceAtlasModel = {
  people: AtlasPerson[];
  edges: AtlasEdge[];
};

function finitePosition(position?: number[]) {
  return position && position.length >= 3 && position.slice(0, 3).every(Number.isFinite)
    ? position.slice(0, 3)
    : undefined;
}

export function toReferenceAtlasModel(
  people: FamilyApiPerson[],
  relationships: FamilyApiRelationship[],
): ReferenceAtlasModel {
  const peopleById = new Set(people.map((person) => person.id));
  return {
    people: people.map((person) => ({
      id: person.id,
      label: person.name || person.shortName || person.legacyId || person.id,
      shortLabel: person.shortName || person.name || person.legacyId || person.id,
      generation: person.generation,
      branch: person.branch || "erman",
      usBranch: person.usBranch,
      years: person.years,
      place: person.place,
      summary: person.summary,
      size: person.size,
      position: finitePosition(person.position),
      mediaCount: person.mediaCount,
      country: person.country,
    })),
    edges: relationships
      .filter((edge) => peopleById.has(edge.sourcePersonId) && peopleById.has(edge.targetPersonId))
      .map((edge) => ({
        id: edge.id,
        sourcePersonId: edge.sourcePersonId,
        targetPersonId: edge.targetPersonId,
        type: edge.type,
        proof: edge.proof,
        note: edge.note,
      })),
  };
}