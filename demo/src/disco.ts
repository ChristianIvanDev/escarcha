import { MAXIMA, MINIMA, PASOS, type Punto } from './motor.ts';

/** Un disco registrador de 24 horas, como los que traían los contenedores: arriba es medianoche y afuera hace más calor. */
export interface Tintas { papel: string; raya: string; raya2: string; texto: string; calor: string; frio: string; banda: string; hielo: string; hielo2: string; brazo: string }

const T_MIN = -2, T_MAX = 18;
const ADENTRO = 0.24, AFUERA = 0.86; // parte del radio que ocupa la gráfica
const VUELTA = Math.PI * 2;

export class Disco {
  readonly puntos: (Punto | undefined)[] = [];
  /** Qué tan tapada está cada lectura, de 0 a 1. */
  readonly hielo = new Float32Array(PASOS);
  paso = 0;
  private lado = 0;
  private dpr = 1;
  private escarcha: HTMLCanvasElement | null = null;
  private papel: HTMLCanvasElement | null = null;
  private readonly lienzo: HTMLCanvasElement;
  private tintas: Tintas;

  constructor(lienzo: HTMLCanvasElement, tintas: Tintas) {
    this.lienzo = lienzo;
    this.tintas = tintas;
    new ResizeObserver(() => { this.medir(); this.dibujar(); }).observe(lienzo);
    this.medir();
  }

  limpiar(): void { this.puntos.length = 0; this.hielo.fill(0); this.paso = 0; }
  pintar(t: Tintas): void { this.tintas = t; this.escarcha = this.papel = null; this.dibujar(); }

  /** Acerca el hielo a lo que toca y dice si todavía falta. */
  animar(dt: number, tapar: boolean): boolean {
    let falta = false;
    for (let i = 0; i < PASOS; i++) {
      const meta = tapar && i < this.paso && !this.puntos[i] ? 1 : 0;
      const v = this.hielo[i]!;
      if (v === meta) continue;
      this.hielo[i] = meta > v ? Math.min(1, v + dt * 1.6) : Math.max(0, v - dt * 1.3);
      falta = true;
    }
    return falta;
  }

  private medir(): void {
    const lado = this.lienzo.clientWidth, dpr = Math.min(2, devicePixelRatio || 1);
    if (!lado || (lado === this.lado && dpr === this.dpr)) return;
    this.lado = lado; this.dpr = dpr;
    this.lienzo.width = this.lienzo.height = Math.round(lado * dpr);
    this.escarcha = this.papel = null;
  }

  private radio(temp: number): number {
    const f = (Math.max(T_MIN, Math.min(T_MAX, temp)) - T_MIN) / (T_MAX - T_MIN);
    return (this.lado / 2) * (ADENTRO + f * (AFUERA - ADENTRO));
  }
  private angulo(paso: number): number { return (paso / PASOS) * VUELTA - Math.PI / 2; }

  private capa(dibujar: (c: CanvasRenderingContext2D) => void): HTMLCanvasElement {
    const l = document.createElement('canvas');
    l.width = l.height = Math.round(this.lado * this.dpr);
    const c = l.getContext('2d')!;
    c.scale(this.dpr, this.dpr);
    c.translate(this.lado / 2, this.lado / 2);
    dibujar(c);
    return l;
  }

  private hacerPapel(): HTMLCanvasElement {
    const { papel, raya, raya2, texto, banda } = this.tintas, R = this.lado / 2;
    return this.capa((c) => {
      const circulo = (r: number) => { c.beginPath(); c.arc(0, 0, r, 0, VUELTA); };
      circulo(R - 1); c.fillStyle = papel; c.fill();
      circulo(this.radio(MAXIMA)); c.arc(0, 0, this.radio(MINIMA), 0, VUELTA, true); c.fillStyle = banda; c.fill();
      c.lineWidth = 1;
      for (let h = 0; h < 24; h++) {
        const a = this.angulo(h * 12), r0 = R * ADENTRO, r1 = R * AFUERA;
        c.beginPath(); c.moveTo(Math.cos(a) * r0, Math.sin(a) * r0); c.lineTo(Math.cos(a) * r1, Math.sin(a) * r1);
        c.strokeStyle = h % 6 ? raya : raya2; c.stroke();
      }
      for (let t = 0; t <= 15; t += 5) { circulo(this.radio(t)); c.strokeStyle = raya; c.stroke(); }
      for (const t of [MINIMA, MAXIMA]) { circulo(this.radio(t)); c.strokeStyle = raya2; c.stroke(); }
      circulo(R * AFUERA); c.strokeStyle = raya2; c.stroke();
      c.fillStyle = texto; c.textAlign = 'center'; c.textBaseline = 'middle';
      c.font = `600 ${Math.max(12, this.lado * 0.034)}px "Hanken Grotesk Variable", sans-serif`;
      for (let h = 0; h < 24; h += 3) {
        const a = this.angulo(h * 12), r = R * 0.93;
        c.fillText(String(h), Math.cos(a) * r, Math.sin(a) * r);
      }
      c.font = `600 ${Math.max(11, this.lado * 0.028)}px "Hanken Grotesk Variable", sans-serif`;
      for (const t of [MINIMA, MAXIMA, 15]) {
        const a = this.angulo(6), r = this.radio(t);
        const x = Math.cos(a) * r, y = Math.sin(a) * r, s = `${t}°`;
        const w = c.measureText(s).width + 6;
        c.fillStyle = papel; c.fillRect(x - w / 2, y - this.lado * 0.018, w, this.lado * 0.036);
        c.fillStyle = texto; c.fillText(s, x, y + 1);
      }
    });
  }

  /** Cristales que crecen de la orilla hacia adentro, siempre iguales. */
  private hacerEscarcha(): HTMLCanvasElement {
    const { hielo, hielo2 } = this.tintas, R = this.lado / 2;
    let s = 20261226;
    const azar = () => { s = (Math.imul(s, 1664525) + 1013904223) >>> 0; return s / 2 ** 32; };
    return this.capa((c) => {
      c.beginPath(); c.arc(0, 0, R - 1, 0, VUELTA); c.fillStyle = hielo; c.fill(); c.clip();
      c.strokeStyle = hielo2; c.lineCap = 'round';
      const rama = (x: number, y: number, a: number, largo: number, nivel: number) => {
        const x2 = x + Math.cos(a) * largo, y2 = y + Math.sin(a) * largo;
        c.lineWidth = Math.max(0.5, (3 - nivel) * this.lado / 620);
        c.globalAlpha = 0.95 - nivel * 0.2;
        c.beginPath(); c.moveTo(x, y); c.lineTo(x2, y2); c.stroke();
        if (nivel >= 2) return;
        const n = nivel === 0 ? 9 : 5;
        for (let k = 1; k <= n; k++) {
          const f = k / (n + 1), l = largo * (nivel === 0 ? 0.34 : 0.4) * (1 - f * 0.75);
          for (const lado of [-1, 1]) rama(x + (x2 - x) * f, y + (y2 - y) * f, a + lado * Math.PI / 3, l, nivel + 1);
        }
      };
      const n = 34;
      for (let i = 0; i < n; i++) {
        const a = ((i + azar() * 0.7) / n) * VUELTA, r = R * (0.9 - azar() * 0.03);
        rama(Math.cos(a) * r, Math.sin(a) * r, a + Math.PI + (azar() - 0.5) * 0.5, R * (0.3 + azar() * 0.42), 0);
      }
    });
  }

  dibujar(): void {
    this.medir();
    if (!this.lado) return;
    const c = this.lienzo.getContext('2d')!, { calor, frio, brazo } = this.tintas, R = this.lado / 2;
    this.papel ??= this.hacerPapel();
    c.setTransform(1, 0, 0, 1, 0, 0);
    c.clearRect(0, 0, this.lienzo.width, this.lienzo.height);
    c.drawImage(this.papel, 0, 0);
    c.setTransform(this.dpr, 0, 0, this.dpr, this.lienzo.width / 2, this.lienzo.height / 2);
    this.trazo(c, 1, frio);
    this.trazo(c, 2, calor);
    this.cubrir(c);
    if (this.paso > 0) {
      const a = this.angulo(this.paso);
      c.strokeStyle = brazo; c.lineWidth = Math.max(2, this.lado * 0.006); c.lineCap = 'round';
      c.beginPath(); c.moveTo(Math.cos(a) * R * 0.17, Math.sin(a) * R * 0.17); c.lineTo(Math.cos(a) * R * AFUERA, Math.sin(a) * R * AFUERA); c.stroke();
    }
    c.beginPath(); c.arc(0, 0, R * 0.17, 0, VUELTA); c.fillStyle = brazo; c.fill();
  }

  private trazo(c: CanvasRenderingContext2D, cual: 1 | 2, color: string): void {
    c.strokeStyle = color; c.lineWidth = Math.max(1.8, this.lado * 0.0055); c.lineJoin = 'round'; c.lineCap = 'round';
    c.beginPath();
    let sigue = false;
    for (let i = 0; i < this.paso; i++) {
      const p = this.puntos[i];
      if (!p) { sigue = false; continue; }
      const a = this.angulo(i + 0.5), r = this.radio(p[cual]);
      if (sigue) c.lineTo(Math.cos(a) * r, Math.sin(a) * r); else c.moveTo(Math.cos(a) * r, Math.sin(a) * r);
      sigue = true;
    }
    c.stroke();
  }

  private cubrir(c: CanvasRenderingContext2D): void {
    const R = this.lado / 2;
    for (let i = 0; i < PASOS;) {
      const v = Math.round(this.hielo[i]! * 12) / 12;
      let j = i + 1;
      while (j < PASOS && Math.round(this.hielo[j]! * 12) / 12 === v) j++;
      if (v > 0) {
        this.escarcha ??= this.hacerEscarcha();
        c.save();
        c.beginPath(); c.moveTo(0, 0); c.arc(0, 0, R * 0.885, this.angulo(i) - 0.002, this.angulo(j) + 0.002); c.closePath(); c.clip();
        c.globalAlpha = v;
        c.drawImage(this.escarcha, -R, -R, this.lado, this.lado);
        c.restore();
      }
      i = j;
    }
  }
}
