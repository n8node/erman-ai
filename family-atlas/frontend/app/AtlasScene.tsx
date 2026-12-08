"use client";

import { useEffect, useMemo, useRef } from "react";
import * as THREE from "three";

type ScenePerson = { id: string; label: string; generation?: number; branch?: string; size?: number; color?: number };
type SceneEdge = { sourcePersonId: string; targetPersonId: string; type: string };

export default function AtlasScene({ people, edges, selectedId, onSelect }: { people: ScenePerson[]; edges: SceneEdge[]; selectedId?: string; onSelect: (id: string) => void }) {
  const host = useRef<HTMLDivElement>(null);
  const layout = useMemo(() => {
    const grouped = new Map<number, ScenePerson[]>();
    people.forEach((person) => { const generation = person.generation ?? 0; grouped.set(generation, [...(grouped.get(generation) || []), person]); });
    const positions = new Map<string, THREE.Vector3>();
    const branchOrder = new Map<string, number>();
    [...new Set(people.map((person) => person.branch || "family"))].sort().forEach((branch, index) => branchOrder.set(branch, index));
    grouped.forEach((items, generation) => {
      const byBranch = new Map<string, ScenePerson[]>();
      items.forEach((person) => { const branch = person.branch || "family"; byBranch.set(branch, [...(byBranch.get(branch) || []), person]); });
      const branches = [...byBranch.entries()].sort((a, b) => (branchOrder.get(a[0]) || 0) - (branchOrder.get(b[0]) || 0));
      let cursor = -(items.length * 1.35) / 2;
      branches.forEach(([, branchPeople]) => {
        branchPeople.forEach((person, index) => positions.set(person.id, new THREE.Vector3(cursor + index * 1.35, (3 - generation) * 3.1, (index % 2) * 0.7)));
        cursor += branchPeople.length * 1.35 + 1.8;
      });
    });
    for (let iteration = 0; iteration < 12; iteration += 1) {
      people.forEach((person) => {
        const point = positions.get(person.id);
        if (!point) return;
        people.forEach((other) => {
          if (person.id === other.id || person.generation !== other.generation) return;
          const otherPoint = positions.get(other.id);
          if (!otherPoint) return;
          const dx = point.x - otherPoint.x;
          const dz = point.z - otherPoint.z;
          const distance = Math.max(Math.hypot(dx, dz), 0.1);
          if (distance < 1.65) { point.x += (dx / distance) * 0.045; point.z += (dz / distance) * 0.02; }
        });
      });
    }
    return positions;
  }, [people]);

  useEffect(() => {
    if (!host.current) return;
    const root = host.current;
    const scene = new THREE.Scene();
    scene.background = new THREE.Color(0x090d15);
    const camera = new THREE.PerspectiveCamera(45, root.clientWidth / Math.max(root.clientHeight, 1), 0.1, 1000);
    camera.position.set(0, 0, 34);
    const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true });
    renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    renderer.setSize(root.clientWidth, root.clientHeight);
    root.appendChild(renderer.domElement);
    const group = new THREE.Group();
    scene.add(group);
    group.add(new THREE.AmbientLight(0xaec5d8, 2));
    const light = new THREE.PointLight(0xffd36a, 35, 30);
    light.position.set(2, 4, 8);
    scene.add(light);
    const nodes: THREE.Object3D[] = [];
    const raycaster = new THREE.Raycaster();
    const pointer = new THREE.Vector2();
    for (const person of people) {
      const position = layout.get(person.id);
      if (!position) continue;
      const mesh = new THREE.Mesh(new THREE.SphereGeometry(Math.max(0.3, Math.min(0.72, (person.size || 1) * 0.28)), 24, 16), new THREE.MeshStandardMaterial({ color: person.color || (person.generation || 0) % 3 === 0 ? 0xdcb45a : 0x8ca8b8, metalness: 0.2, roughness: 0.38, emissive: person.id === selectedId ? 0x9d661e : 0x000000, emissiveIntensity: person.id === selectedId ? 1.1 : 0 }));
      mesh.position.copy(position);
      mesh.userData.personId = person.id;
      group.add(mesh);
      nodes.push(mesh);
    }
    const linePositions: number[] = [];
    edges.forEach((edge) => { const source = layout.get(edge.sourcePersonId); const target = layout.get(edge.targetPersonId); if (!source || !target) return; const midpoint = source.clone().lerp(target, 0.5); midpoint.y = target.y; linePositions.push(source.x, source.y, source.z, midpoint.x, midpoint.y, midpoint.z, midpoint.x, midpoint.y, midpoint.z, target.x, target.y, target.z); });
    const lineGeometry = new THREE.BufferGeometry();
    lineGeometry.setAttribute("position", new THREE.Float32BufferAttribute(linePositions, 3));
    group.add(new THREE.LineSegments(lineGeometry, new THREE.LineBasicMaterial({ color: 0x5b9aa6, transparent: true, opacity: 0.3 })));
    const rings = [2.2, 4.2, 6.2].map((radius) => {
      const ring = new THREE.Mesh(new THREE.RingGeometry(radius - 0.004, radius, 96), new THREE.MeshBasicMaterial({ color: 0x6a7a8b, transparent: true, opacity: 0.35, side: THREE.DoubleSide }));
      ring.rotation.x = Math.PI / 2;
      group.add(ring);
      return ring;
    });
    let dragging = false;
    let lastX = 0;
    const onPointerDown = (event: PointerEvent) => { dragging = true; lastX = event.clientX; root.setPointerCapture(event.pointerId); };
    const onPointerUp = () => { dragging = false; };
    const onPointerMove = (event: PointerEvent) => { if (dragging) group.rotation.y += (event.clientX - lastX) * 0.006; lastX = event.clientX; };
    const onWheel = (event: WheelEvent) => { camera.position.z = THREE.MathUtils.clamp(camera.position.z + event.deltaY * 0.01, 12, 80); };
    const onClick = (event: MouseEvent) => { if (dragging) return; const rect = renderer.domElement.getBoundingClientRect(); pointer.x = ((event.clientX - rect.left) / rect.width) * 2 - 1; pointer.y = -((event.clientY - rect.top) / rect.height) * 2 + 1; raycaster.setFromCamera(pointer, camera); const hit = raycaster.intersectObjects(nodes)[0]; if (hit?.object.userData.personId) onSelect(hit.object.userData.personId); };
    root.addEventListener("pointerdown", onPointerDown); root.addEventListener("pointerup", onPointerUp); root.addEventListener("pointermove", onPointerMove); root.addEventListener("wheel", onWheel, { passive: true }); root.addEventListener("click", onClick);
    const resize = () => { camera.aspect = root.clientWidth / Math.max(root.clientHeight, 1); camera.updateProjectionMatrix(); renderer.setSize(root.clientWidth, root.clientHeight); };
    window.addEventListener("resize", resize);
    const bounds = new THREE.Box3().setFromObject(group);
    group.position.sub(bounds.getCenter(new THREE.Vector3()));
    const graphSize = bounds.getSize(new THREE.Vector3());
    camera.position.z = THREE.MathUtils.clamp(Math.max(graphSize.x, graphSize.y) * 1.15, 24, 58);
    let frame = 0;
    const animate = () => { frame = requestAnimationFrame(animate); rings.forEach((ring, index) => { ring.rotation.z += 0.0008 * (index + 1); }); renderer.render(scene, camera); };
    animate();
    return () => { cancelAnimationFrame(frame); window.removeEventListener("resize", resize); root.removeEventListener("pointerdown", onPointerDown); root.removeEventListener("pointerup", onPointerUp); root.removeEventListener("pointermove", onPointerMove); root.removeEventListener("wheel", onWheel); root.removeEventListener("click", onClick); renderer.dispose(); lineGeometry.dispose(); root.replaceChildren(); };
  }, [edges, layout, people, selectedId, onSelect]);

  return <div ref={host} style={{ position: "absolute", inset: 0 }} aria-label="Three.js Family Atlas scene" />;
}