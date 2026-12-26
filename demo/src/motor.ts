/** Lo que devuelve el motor en Go (demo/motor) en cada paso de cinco minutos. */
export type Clase = 'bien' | 'calor' | 'frio' | 'sin_datos';
export type Estado = 'bien' | 'duda' | 'riesgo';
export interface Tramo { clase: Clase; desde: number; hasta: number }
export interface Resultado { estado: Estado; fuera_min: number; fuera_max: number; sin_datos: number; tramos: Tramo[] }
export type Punto = [paso: number, suministro: number, retorno: number];
export interface Noticia { supo: number; paso: number; estado: Estado; texto: string }
export interface Foto {
  hora: number; real: Punto; llegaron: Punto[]; guardado: number;
  verdad: Resultado; oficina: Resultado; ultima: boolean; aviso: Noticia | null; fin: boolean;
}
interface Crudo { empezar(semilla: number): void; avanzar(frio: boolean, senal: boolean): string }
declare const Go: new () => { importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> };

export interface Motor { empezar(semilla: number): void; avanzar(frio: boolean, senal: boolean): Foto }

/** Necesita que wasm_exec.js ya esté cargado. */
export async function arrancar(bytes: BufferSource): Promise<Motor> {
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  void go.run(instance);
  const m = (globalThis as unknown as { escarchaMotor: Crudo }).escarchaMotor;
  return { empezar: (s) => m.empezar(s), avanzar: (f, s) => JSON.parse(m.avanzar(f, s)) as Foto };
}

export const PASOS = 288;
export const MINIMA = 2;
export const MAXIMA = 8;

export function duracion(s: number): string {
  const m = Math.floor(s / 60), h = Math.floor(m / 60);
  return h === 0 ? `${m} min` : m % 60 === 0 ? `${h} h` : `${h} h ${m % 60} min`;
}

/** «Entre 10 min y 3 h», «30 min» o «Nada», según lo que se sabe. */
export function margen(r: Resultado): string {
  if (r.fuera_max - r.fuera_min >= 60) return `Entre ${duracion(r.fuera_min)} y ${duracion(r.fuera_max)}`;
  return r.fuera_min === 0 ? 'Nada' : duracion(r.fuera_min);
}

export const reloj = (s: number) => `${String(Math.floor(s / 3600) % 24).padStart(2, '0')}:${String(Math.floor(s / 60) % 60).padStart(2, '0')}`;
