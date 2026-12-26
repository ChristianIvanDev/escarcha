import { readFileSync } from 'node:fs';
import { beforeAll, expect, test } from 'vitest';
import { arrancar, duracion, margen, PASOS, type Foto, type Motor } from '../src/motor.ts';

let m: Motor;
beforeAll(async () => {
  (0, eval)(readFileSync('public/wasm_exec.js', 'utf8'));
  m = await arrancar(readFileSync('public/escarcha.wasm'));
});

const viaje = (frio: (i: number) => boolean, senal: (i: number) => boolean): Foto[] => {
  m.empezar(1);
  return Array.from({ length: PASOS }, (_, i) => m.avanzar(frio(i), senal(i)));
};

test('el motor compilado cuenta el mismo viaje', () => {
  const fotos = viaje((i) => i < 138 || i >= 168, (i) => i < 108 || i >= 204);
  const antes = fotos[190]!, fin = fotos.at(-1)!;
  expect(antes.ultima).toBe(true);
  expect(antes.verdad.estado).toBe('riesgo');
  expect(antes.oficina.estado).toBe('duda');
  expect(antes.guardado).toBe(191 - 108);
  expect(margen(antes.oficina)).toMatch(/^Entre 0 min y \d h/);
  expect(fin.fin).toBe(true);
  expect(margen(fin.oficina)).toBe(margen(fin.verdad));
  expect(new Set(fotos.flatMap((f) => f.llegaron.map((p) => p[0]))).size).toBe(PASOS);
  expect(m.avanzar(true, true).fin).toBe(true); // de más no truena
});

test('escribe bien las duraciones', () => {
  expect([59, 60, 3600, 12_000].map(duracion)).toEqual(['0 min', '1 min', '1 h', '3 h 20 min']);
});
