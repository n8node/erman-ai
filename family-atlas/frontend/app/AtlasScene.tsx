"use client";

import { useEffect, useRef } from "react";
import * as THREE from "three";

type ScenePerson = { id: string; label: string; x: number; y: number; z: number; color?: number };

export default function AtlasScene({ people, onSelect }: { people: ScenePerson[]; onSelect: (id: string) => void }) {
  const host = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!host.current) return;
    const root = host.current;
    const scene = new THREE.Scene();
    scene.background = new THREE.Color(0x090d15);
    const camera = new THREE.PerspectiveCamera(45, root.clientWidth / Math.max(root.clientHeight, 1), 0.1, 1000);
    camera.position.set(0, 2, 13);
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
    const geometry = new THREE.SphereGeometry(0.55, 32, 20);
    for (const person of people) {
      const mesh = new THREE.Mesh(geometry, new THREE.MeshStandardMaterial({ color: person.color || 0xdcb45a, metalness: 0.25, roughness: 0.4 }));
      mesh.position.set(person.x, person.y, person.z);
      mesh.userData.personId = person.id;
      group.add(mesh);
      nodes.push(mesh);
    }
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
    const onWheel = (event: WheelEvent) => { camera.position.z = THREE.MathUtils.clamp(camera.position.z + event.deltaY * 0.01, 5, 24); };
    const onClick = (event: MouseEvent) => { if (dragging) return; const rect = renderer.domElement.getBoundingClientRect(); pointer.x = ((event.clientX - rect.left) / rect.width) * 2 - 1; pointer.y = -((event.clientY - rect.top) / rect.height) * 2 + 1; raycaster.setFromCamera(pointer, camera); const hit = raycaster.intersectObjects(nodes)[0]; if (hit?.object.userData.personId) onSelect(hit.object.userData.personId); };
    root.addEventListener("pointerdown", onPointerDown); root.addEventListener("pointerup", onPointerUp); root.addEventListener("pointermove", onPointerMove); root.addEventListener("wheel", onWheel, { passive: true }); root.addEventListener("click", onClick);
    const resize = () => { camera.aspect = root.clientWidth / Math.max(root.clientHeight, 1); camera.updateProjectionMatrix(); renderer.setSize(root.clientWidth, root.clientHeight); };
    window.addEventListener("resize", resize);
    let frame = 0;
    const animate = () => { frame = requestAnimationFrame(animate); rings.forEach((ring, index) => { ring.rotation.z += 0.0008 * (index + 1); }); renderer.render(scene, camera); };
    animate();
    return () => { cancelAnimationFrame(frame); window.removeEventListener("resize", resize); root.removeEventListener("pointerdown", onPointerDown); root.removeEventListener("pointerup", onPointerUp); root.removeEventListener("pointermove", onPointerMove); root.removeEventListener("wheel", onWheel); root.removeEventListener("click", onClick); renderer.dispose(); geometry.dispose(); root.replaceChildren(); };
  }, [people, onSelect]);

  return <div ref={host} style={{ position: "absolute", inset: 0 }} aria-label="Three.js Family Atlas scene" />;
}