"use client";

import { useEffect, useMemo, useRef } from "react";
import * as THREE from "three";
import { OrbitControls } from "three/examples/jsm/controls/OrbitControls.js";
import { CSS2DObject, CSS2DRenderer } from "three/examples/jsm/renderers/CSS2DRenderer.js";

export type AtlasPerson = {
  id: string; label: string; shortLabel?: string; generation?: number; branch?: string; usBranch?: string;
  years?: string; place?: string; summary?: string; size?: number; color?: number; proof?: string;
  position?: number[]; mediaCount?: number; country?: string; importance?: number;
};
export type AtlasEdge = { id?: string; sourcePersonId: string; targetPersonId: string; type: string; proof?: string; note?: string };
export type AtlasSceneState = { showLabels: boolean; autoRotate: boolean; sideView: boolean; activeEdgeTypes: string[]; focusedIds?: string[] | null; hoveredId?: string | null };
type Props = { people: AtlasPerson[]; edges: AtlasEdge[]; selectedId?: string; state: AtlasSceneState; onSelect: (id: string) => void; onHover: (id: string | null) => void; onEdgeHover: (edge: AtlasEdge | null) => void };
type SceneProps = Props & { className?: string };

const EDGE_COLORS: Record<string, number> = { parent: 0xe0b054, spouse: 0xe07864, sibling: 0x48b5b0, uncle: 0x5cc8ff, hypothesis: 0xb388ff };
const BRANCH_COLORS = [0xe0b054, 0xf97316, 0x10b981, 0x06b6d4, 0xd946ef, 0xfb7185, 0x3b82f6, 0xa78bfa];
const generationY = (generation = 0) => 24 - generation * 9;

function hexCss(value: number) { return `#${value.toString(16).padStart(6, "0")}`; }
function countryFlag(country?: string) { const key = (country || "").toLowerCase(); return key.includes("us") || key.includes("сша") ? "🇺🇸" : key.includes("ua") || key.includes("укра") ? "🇺🇦" : key.includes("il") || key.includes("изра") ? "🇮🇱" : "🇷🇺"; }

function buildLayout(people: AtlasPerson[]) {
  const positions = new Map<string, THREE.Vector3>();
  const branchIndex = new Map<string, number>();
  [...new Set(people.map((p) => p.branch || "erman"))].sort().forEach((branch, index) => branchIndex.set(branch, index));
  const grouped = new Map<number, AtlasPerson[]>();
  people.forEach((p) => grouped.set(p.generation ?? 0, [...(grouped.get(p.generation ?? 0) || []), p]));
  grouped.forEach((items, generation) => {
    const totalBranches = Math.max(branchIndex.size, 1);
    items.forEach((person, index) => {
      if (person.position && person.position.length >= 3) {
        positions.set(person.id, new THREE.Vector3(person.position[0] * 2.55, person.position[1] * 1.55, person.position[2] * 2.25));
        return;
      }
      const branch = branchIndex.get(person.branch || "erman") || 0;
      const sameBranch = items.filter((item) => (item.branch || "erman") === (person.branch || "erman"));
      const local = sameBranch.indexOf(person);
      const band = (branch - (totalBranches - 1) / 2) * 15;
      positions.set(person.id, new THREE.Vector3(band + (local - (sameBranch.length - 1) / 2) * 2.8, generationY(generation), (local % 3 - 1) * 2.2));
    });
  });
  return positions;
}

export default function AtlasScene({ people, edges, selectedId, state, onSelect, onHover, onEdgeHover, className }: SceneProps) {
  const host = useRef<HTMLDivElement>(null);
  const layout = useMemo(() => buildLayout(people), [people]);
  const cameraPose = useRef<{ position: THREE.Vector3; quaternion: THREE.Quaternion; target: THREE.Vector3 } | null>(null);
  const propsRef = useRef({ selectedId, state, onSelect, onHover, onEdgeHover });
  propsRef.current = { selectedId, state, onSelect, onHover, onEdgeHover };
  useEffect(() => {
    if (!host.current) return;
    const root = host.current;
    if (people.length === 0) {
      root.innerHTML = "<div style=\"display:grid;place-items:center;width:100%;height:100%;min-height:100vh;color:#9ba4b5;font:13px Arial,sans-serif\">Загрузка узлов атласа…</div>";
      return () => root.replaceChildren();
    }
    const initialState = propsRef.current.state;
    const scene = new THREE.Scene();
    scene.fog = new THREE.FogExp2(0x0b0e14, 0.0018);
    const camera = new THREE.PerspectiveCamera(46, root.clientWidth / Math.max(root.clientHeight, 1), 0.1, 900);
    const homePosition = new THREE.Vector3(4, 16, 228);
    if (cameraPose.current) {
      camera.position.copy(cameraPose.current.position);
      camera.quaternion.copy(cameraPose.current.quaternion);
    } else {
      camera.position.copy(homePosition);
    }
    let renderer: THREE.WebGLRenderer;
    try {
      renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true });
    } catch (error) {
      const fallback = document.createElement("div");
      fallback.style.cssText = "display:grid;place-items:center;width:100%;height:100%;min-height:100vh;padding:24px;box-sizing:border-box;color:#cbd5e1;text-align:center;font:13px Arial,sans-serif;";
      fallback.innerHTML = `<div style="max-width:520px;padding:20px;border:1px solid #664b35;border-radius:12px;background:rgba(18,25,37,.88)"><strong style="color:#e0b054">3D-рендерер временно недоступен</strong><p style="color:#9ba4b5">Проверьте поддержку WebGL в браузере и обновите страницу.</p><small style="color:#64748b">${error instanceof Error ? error.message : "WebGL initialization failed"}</small></div>`;
      root.replaceChildren(fallback);
      return () => root.replaceChildren();
    }
    const getSize = () => ({ width: Math.max(root.clientWidth, 1), height: Math.max(root.clientHeight, 1) });
    const initialSize = getSize();
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2)); renderer.setSize(initialSize.width, initialSize.height); renderer.toneMapping = THREE.ACESFilmicToneMapping; renderer.toneMappingExposure = 1.15; renderer.outputColorSpace = THREE.SRGBColorSpace;
    root.appendChild(renderer.domElement);
    const labels = new CSS2DRenderer(); labels.setSize(root.clientWidth, root.clientHeight); labels.domElement.style.position = "absolute"; labels.domElement.style.inset = "0"; labels.domElement.style.pointerEvents = "none"; root.appendChild(labels.domElement);
    const controls = new OrbitControls(camera, renderer.domElement); controls.enableDamping = true; controls.dampingFactor = 0.06; controls.minDistance = 6; controls.maxDistance = 420; controls.target.copy(cameraPose.current?.target || new THREE.Vector3(4, -2, 0)); controls.autoRotate = initialState.autoRotate; controls.autoRotateSpeed = 0.45;
    if (initialState.sideView && !cameraPose.current) { camera.position.set(4, 4, 228); controls.target.set(4, -2, 0); }
    scene.add(new THREE.AmbientLight(0xdce6f5, 0.75)); const key = new THREE.PointLight(0xffe1a8, 1.8, 150); key.position.set(22, 32, 30); scene.add(key); const fill = new THREE.PointLight(0x5da9e9, 1.1, 140); fill.position.set(-28, -14, 24); scene.add(fill);
    const starPositions = new Float32Array(360 * 3); for (let i = 0; i < 360; i += 1) { starPositions[i * 3] = (Math.random() - 0.5) * 160; starPositions[i * 3 + 1] = (Math.random() - 0.5) * 100; starPositions[i * 3 + 2] = (Math.random() - 0.5) * 140 - 15; } const stars = new THREE.BufferGeometry(); stars.setAttribute("position", new THREE.BufferAttribute(starPositions, 3)); scene.add(new THREE.Points(stars, new THREE.PointsMaterial({ color: 0xc9b896, size: 0.22, transparent: true, opacity: 0.35 })));
    const graph = new THREE.Group(); scene.add(graph); const meshes = new Map<string, THREE.Mesh>(); const labelObjects = new Map<string, CSS2DObject>(); const edgeLines: { edge: AtlasEdge; line: THREE.Line; material: THREE.LineBasicMaterial | THREE.LineDashedMaterial }[] = [];
    const nodeRadii = new Map<string, number>();
    const fly = { active: false, started: 0, duration: 720, fromPosition: new THREE.Vector3(), toPosition: new THREE.Vector3(), fromTarget: new THREE.Vector3(), toTarget: new THREE.Vector3() };
    const beginFly = (position: THREE.Vector3, target: THREE.Vector3, duration = 720) => { fly.active = true; fly.started = performance.now(); fly.duration = duration; fly.fromPosition.copy(camera.position); fly.toPosition.copy(position); fly.fromTarget.copy(controls.target); fly.toTarget.copy(target); };
    const branchMap = new Map<string, number>(); [...new Set(people.map((p) => p.branch || "erman"))].sort().forEach((branch, index) => branchMap.set(branch, BRANCH_COLORS[index % BRANCH_COLORS.length]));
    const focusedIds = initialState.focusedIds ? new Set(initialState.focusedIds) : null;
    people.forEach((person) => { const position = layout.get(person.id); if (!position) return; const color = person.color || branchMap.get(person.branch || "erman") || 0xe0b054; const connected = !selectedId || person.id === selectedId || edges.some((edge) => (edge.sourcePersonId === selectedId && edge.targetPersonId === person.id) || (edge.targetPersonId === selectedId && edge.sourcePersonId === person.id)); const inFocus = !focusedIds || focusedIds.has(person.id); const visibleOpacity = connected && inFocus ? 1 : 0.14; const radius = Math.max(0.65, Math.min(2.2, (person.size || 1) * 1.25)); const material = new THREE.MeshStandardMaterial({ color, emissive: color, emissiveIntensity: person.id === selectedId ? 0.95 : connected && inFocus ? 0.38 : 0.05, roughness: 0.25, metalness: 0.14, transparent: true, opacity: visibleOpacity }); const mesh = new THREE.Mesh(new THREE.SphereGeometry(radius, 32, 24), material); mesh.position.copy(position); mesh.userData.personId = person.id; graph.add(mesh); meshes.set(person.id, mesh); nodeRadii.set(person.id, radius);
      const halo = new THREE.Mesh(new THREE.SphereGeometry(mesh.geometry.boundingSphere?.radius ? mesh.geometry.boundingSphere.radius * 1.35 : 1.4, 20, 20), new THREE.MeshBasicMaterial({ color, transparent: true, opacity: 0.14, depthWrite: false })); mesh.add(halo); if ((person.mediaCount || 0) > 0) { const ring = new THREE.Mesh(new THREE.RingGeometry(1.2, 1.34, 32), new THREE.MeshBasicMaterial({ color: 0xf4d898, side: THREE.DoubleSide, transparent: true, opacity: 0.65 })); ring.rotation.x = Math.PI / 2.6; mesh.add(ring); }
      const label = document.createElement("button");
      label.type = "button";
      label.style.cssText = `pointer-events:auto;display:block;min-width:72px;padding:4px 8px;border:1px solid ${hexCss(color)}66;border-radius:6px;background:rgba(11,14,20,.86);color:#efeae0;font-family:Arial,sans-serif;white-space:nowrap;text-align:center;cursor:pointer;user-select:none;box-sizing:border-box;transform:translateY(-3px);`;
      const nameLine = document.createElement("span");
      nameLine.textContent = person.shortLabel || person.label;
      nameLine.style.cssText = "display:block;font:600 11px/14px Arial,sans-serif;color:#efeae0;white-space:nowrap;";
      const metaLine = document.createElement("span");
      metaLine.textContent = `${person.years || ""}${person.country ? ` ${countryFlag(person.country)} ${person.place || ""}` : ""}`.trim();
      metaLine.style.cssText = "display:block;margin-top:1px;font:500 9px/11px monospace;color:#e0b054;white-space:nowrap;";
      label.append(nameLine, metaLine);
      label.onclick = (event) => { event.stopPropagation(); propsRef.current.onSelect(person.id); };
      const labelObject = new CSS2DObject(label); labelObject.position.set(0, 1.8, 0); labelObject.visible = initialState.showLabels && (connected || person.id === propsRef.current.selectedId); mesh.add(labelObject); labelObjects.set(person.id, labelObject);
    });
    const branchGroups = new Map<string, THREE.Vector3[]>(); people.forEach((person) => { const point = layout.get(person.id); if (point) branchGroups.set(person.branch || "erman", [...(branchGroups.get(person.branch || "erman") || []), point]); });
    branchGroups.forEach((points, branch) => { if (points.length < 3) return; const center = points.reduce((sum, point) => sum.add(point), new THREE.Vector3()).multiplyScalar(1 / points.length); const rx = Math.max(7, ...points.map((point) => Math.abs(point.x - center.x) + 4)); const rz = Math.max(5, ...points.map((point) => Math.abs(point.z - center.z) + 3)); const island = new THREE.Group(); island.position.set(center.x, Math.min(...points.map((point) => point.y)) - 2.4, center.z); const disc = new THREE.Mesh(new THREE.CircleGeometry(1, 64), new THREE.MeshBasicMaterial({ color: branchMap.get(branch) || 0xe0b054, transparent: true, opacity: 0.075, side: THREE.DoubleSide, depthWrite: false })); disc.rotation.x = -Math.PI / 2; disc.scale.set(rx, rz, 1); island.add(disc); const ringPoints = Array.from({ length: 65 }, (_, index) => { const angle = (index / 64) * Math.PI * 2; return new THREE.Vector3(Math.cos(angle) * rx, 0.05, Math.sin(angle) * rz); }); island.add(new THREE.Line(new THREE.BufferGeometry().setFromPoints(ringPoints), new THREE.LineBasicMaterial({ color: branchMap.get(branch) || 0xe0b054, transparent: true, opacity: 0.3 }))); graph.add(island); const beacon = document.createElement("button"); beacon.type = "button"; beacon.textContent = `${branch} · ${points.length}`; beacon.style.cssText = `pointer-events:auto;padding:5px 11px;border-radius:999px;background:rgba(14,19,28,.82);border:1px solid ${hexCss(branchMap.get(branch) || 0xe0b054)}88;color:#e6ecf5;font:600 11px Arial,sans-serif;white-space:nowrap;cursor:pointer;box-shadow:0 6px 18px rgba(0,0,0,.38);`; beacon.onclick = (event) => { event.stopPropagation(); propsRef.current.onHover(null); beginFly(center.clone().add(new THREE.Vector3(4, 5, Math.max(rx, rz) * 2.8)), center, 720); }; const beaconObject = new CSS2DObject(beacon); beaconObject.position.set(center.x, Math.max(...points.map((point) => point.y)) + 4.5, center.z); scene.add(beaconObject); });
    const generations = [...new Set(people.map((p) => p.generation ?? 0))]; generations.forEach((generation) => { const ring = new THREE.Mesh(new THREE.RingGeometry(33.5, 33.65, 96), new THREE.MeshBasicMaterial({ color: 0xe0b054, side: THREE.DoubleSide, transparent: true, opacity: 0.09 })); ring.rotation.x = Math.PI / 2; ring.position.y = generationY(generation); graph.add(ring); const el = document.createElement("div"); el.textContent = `ПОКОЛЕНИЕ ${generation + 1}`; el.style.cssText = "pointer-events:none;padding:3px 8px;border:1px solid rgba(224,176,84,.18);border-radius:999px;background:rgba(11,14,20,.5);color:rgba(224,176,84,.62);font:11px monospace;letter-spacing:.06em;white-space:nowrap;"; const object = new CSS2DObject(el); object.position.set(-38, generationY(generation), 0); scene.add(object); });
    edges.forEach((edge, index) => { const a = layout.get(edge.sourcePersonId); const b = layout.get(edge.targetPersonId); if (!a || !b) return; const inFocus = !focusedIds || (focusedIds.has(edge.sourcePersonId) && focusedIds.has(edge.targetPersonId)); const touchesSelected = !selectedId || edge.sourcePersonId === selectedId || edge.targetPersonId === selectedId; const mid = a.clone().lerp(b, 0.5); mid.z += (index % 2 ? -1 : 1) * Math.min(a.distanceTo(b) * 0.12, 2.8); if (Math.abs(a.y - b.y) < 1) mid.y += 1.4; const curve = new THREE.QuadraticBezierCurve3(a, mid, b); const samples = curve.getPoints(48); const sourceRadius = nodeRadii.get(edge.sourcePersonId) || 1; const targetRadius = nodeRadii.get(edge.targetPersonId) || 1; while (samples.length > 3 && samples[0].distanceTo(a) < sourceRadius) samples.shift(); while (samples.length > 3 && samples[samples.length - 1].distanceTo(b) < targetRadius) samples.pop(); const geometry = new THREE.BufferGeometry().setFromPoints(samples); const color = EDGE_COLORS[edge.type] || EDGE_COLORS.parent; const opacity = inFocus && touchesSelected ? 0.88 : inFocus ? 0.22 : 0.04; const material = edge.type === "hypothesis" ? new THREE.LineDashedMaterial({ color, dashSize: 0.75, gapSize: 0.45, transparent: true, opacity }) : new THREE.LineBasicMaterial({ color, transparent: true, opacity }); const line = new THREE.Line(geometry, material); line.userData.edge = edge; line.visible = initialState.activeEdgeTypes.includes(edge.type); if (edge.type === "hypothesis") line.computeLineDistances(); graph.add(line); edgeLines.push({ edge, line, material }); });
    const nodeBounds = new THREE.Box3(); meshes.forEach((mesh) => nodeBounds.expandByPoint(mesh.position));
    if (!cameraPose.current && !nodeBounds.isEmpty()) { const center = nodeBounds.getCenter(new THREE.Vector3()); const size = nodeBounds.getSize(new THREE.Vector3()); const maxDimension = Math.max(size.x, size.y, 18); const distance = THREE.MathUtils.clamp(maxDimension / (2 * Math.tan(THREE.MathUtils.degToRad(camera.fov) / 2)) * 1.45, 42, 260); controls.target.copy(center); camera.position.copy(center.clone().add(new THREE.Vector3(4, 8, distance))); camera.lookAt(center); }
    const raycaster = new THREE.Raycaster(); raycaster.params.Line.threshold = 0.75; const pointer = new THREE.Vector2(); let pointerDown = { x: 0, y: 0 }; const updatePointer = (event: PointerEvent) => { const rect = renderer.domElement.getBoundingClientRect(); pointer.x = ((event.clientX - rect.left) / rect.width) * 2 - 1; pointer.y = -((event.clientY - rect.top) / rect.height) * 2 + 1; };
    const pointerDownHandler = (event: PointerEvent) => { pointerDown = { x: event.clientX, y: event.clientY }; };
    const pointerUpHandler = (event: PointerEvent) => { if (Math.hypot(event.clientX - pointerDown.x, event.clientY - pointerDown.y) > 6) return; updatePointer(event); raycaster.setFromCamera(pointer, camera); const hit = raycaster.intersectObjects([...meshes.values()])[0]; if (hit?.object.userData.personId) { const id = hit.object.userData.personId as string; const point = layout.get(id); if (point) beginFly(point.clone().add(new THREE.Vector3(6, 3.5, 22)), point.clone().add(new THREE.Vector3(3, 0, 0)), 780); propsRef.current.onSelect(id); } else { const edgeHit = raycaster.intersectObjects(edgeLines.map((item) => item.line))[0]; if (edgeHit?.object.userData.edge) propsRef.current.onEdgeHover(edgeHit.object.userData.edge); } };
    const moveHandler = (event: PointerEvent) => { updatePointer(event); raycaster.setFromCamera(pointer, camera); const hit = raycaster.intersectObjects([...meshes.values()])[0]; if (hit?.object.userData.personId) { propsRef.current.onHover(hit.object.userData.personId); propsRef.current.onEdgeHover(null); renderer.domElement.style.cursor = "pointer"; return; } propsRef.current.onHover(null); const edgeHit = raycaster.intersectObjects(edgeLines.map((item) => item.line))[0]; propsRef.current.onEdgeHover(edgeHit?.object.userData.edge || null); renderer.domElement.style.cursor = edgeHit ? "help" : "grab"; };
    renderer.domElement.addEventListener("pointerdown", pointerDownHandler); renderer.domElement.addEventListener("pointerup", pointerUpHandler); renderer.domElement.addEventListener("pointermove", moveHandler); const resize = () => { const size = getSize(); camera.aspect = size.width / size.height; camera.updateProjectionMatrix(); renderer.setSize(size.width, size.height); labels.setSize(size.width, size.height); }; window.addEventListener("resize", resize); const resizeObserver = new ResizeObserver(resize); resizeObserver.observe(root);
    let previousSideView = initialState.sideView; const centerForCamera = nodeBounds.getCenter(new THREE.Vector3()); const cameraDistance = camera.position.distanceTo(controls.target);
    controls.addEventListener("start", () => { fly.active = false; });
    let frame = 0; let renderFailed = false; const animate = () => { frame = requestAnimationFrame(animate); if (renderFailed) return; try { const current = propsRef.current; const currentState = current.state; controls.autoRotate = currentState.autoRotate; if (currentState.sideView !== previousSideView) { previousSideView = currentState.sideView; const sidePosition = centerForCamera.clone().add(new THREE.Vector3(0, 1, cameraDistance)); const homePosition = centerForCamera.clone().add(new THREE.Vector3(4, 8, cameraDistance)); beginFly(currentState.sideView ? sidePosition : homePosition, centerForCamera, 750); } if (fly.active) { const progress = Math.min((performance.now() - fly.started) / fly.duration, 1); const eased = 1 - Math.pow(1 - progress, 3); camera.position.lerpVectors(fly.fromPosition, fly.toPosition, eased); controls.target.lerpVectors(fly.fromTarget, fly.toTarget, eased); if (progress >= 1) fly.active = false; } const currentFocus = currentState.focusedIds ? new Set(currentState.focusedIds) : null; meshes.forEach((mesh, id) => { const isSelected = id === current.selectedId; const isConnected = !current.selectedId || id === current.selectedId || edges.some((edge) => (edge.sourcePersonId === current.selectedId && edge.targetPersonId === id) || (edge.targetPersonId === current.selectedId && edge.sourcePersonId === id)); const visible = isConnected && (!currentFocus || currentFocus.has(id)); const material = mesh.material as THREE.MeshStandardMaterial; material.opacity = visible ? 1 : 0.14; material.emissiveIntensity = isSelected ? 0.95 : visible ? 0.38 : 0.05; const label = labelObjects.get(id); if (label) label.visible = currentState.showLabels && visible; }); edgeLines.forEach(({ edge, line, material }) => { const currentFocusVisible = !currentFocus || (currentFocus.has(edge.sourcePersonId) && currentFocus.has(edge.targetPersonId)); const touches = !current.selectedId || edge.sourcePersonId === current.selectedId || edge.targetPersonId === current.selectedId; line.visible = currentState.activeEdgeTypes.includes(edge.type); material.opacity = currentFocusVisible && touches ? 0.88 : currentFocusVisible ? 0.22 : 0.04; }); controls.update(); cameraPose.current = { position: camera.position.clone(), quaternion: camera.quaternion.clone(), target: controls.target.clone() }; renderer.render(scene, camera); labels.render(scene, camera); } catch (error) { renderFailed = true; console.error("Family Atlas render loop failed", error); const fallback = document.createElement("div"); fallback.style.cssText = "position:absolute;inset:0;display:grid;place-items:center;padding:24px;box-sizing:border-box;color:#cbd5e1;text-align:center;font:13px Arial,sans-serif;pointer-events:none;"; fallback.innerHTML = `<div style=\"max-width:520px;padding:20px;border:1px solid #664b35;border-radius:12px;background:rgba(18,25,37,.9)\"><strong style=\"color:#e0b054\">3D-рендерер остановлен</strong><p style=\"color:#9ba4b5\">Ошибка WebGL/Three.js. Откройте консоль браузера для подробностей.</p><small style=\"color:#64748b\">${error instanceof Error ? error.message : "Unknown render error"}</small></div>`; root.appendChild(fallback); } }; animate();
    return () => { cancelAnimationFrame(frame); window.removeEventListener("resize", resize); resizeObserver.disconnect(); renderer.domElement.removeEventListener("pointerdown", pointerDownHandler); renderer.domElement.removeEventListener("pointerup", pointerUpHandler); renderer.domElement.removeEventListener("pointermove", moveHandler); controls.dispose(); renderer.dispose(); labels.domElement.remove(); root.replaceChildren(); };
  }, [edges, layout, people]);
  return <div ref={host} className={className || "atlasScene"} style={{ position: "absolute", inset: 0, width: "100%", height: "100%", minHeight: "100vh", zIndex: 1 }} aria-label="Интерактивный 3D семейный атлас" />;
}