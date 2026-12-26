import '@fontsource-variable/big-shoulders-stencil/wght.css';
import '@fontsource-variable/hanken-grotesk/index.css';
import './estilo.css';
import { descargo } from './descargo.ts';
import { Disco, type Tintas } from './disco.ts';
import { arrancar, duracion, margen, PASOS, reloj, type Foto, type Motor } from './motor.ts';

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const RITMO = 150; // milisegundos por cada cinco minutos de viaje
const quieto = matchMedia('(prefers-reduced-motion: reduce)');
const oscuro = matchMedia('(prefers-color-scheme: dark)');

const frio = $<HTMLButtonElement>('frio'), senal = $<HTMLButtonElement>('senal');
const pausa = $<HTMLButtonElement>('pausa'), otro = $<HTMLButtonElement>('otro');
const avisos = $<HTMLOListElement>('avisos');

/** El viaje de ejemplo: a las 9 se pierde la señal y, mientras nadie ve, se apaga el frío. */
const ejemplo = (paso: number) => ({ frio: paso < 138 || paso >= 168, senal: paso < 108 || paso >= 204 });

let motor: Motor, dentro: Disco, oficina: Disco;
let semilla = 1, solo = true, andando = false, fin = false, paso = 0, cuenta = 0, antes = 0;

const encendido = (b: HTMLButtonElement) => b.getAttribute('aria-checked') === 'true';
const poner = (b: HTMLButtonElement, si: boolean) => { if (encendido(b) !== si) b.setAttribute('aria-checked', String(si)); };
const texto = (id: string, s: string) => { const e = $(id); if (e.textContent !== s) e.textContent = s; };

function tintas(): Tintas {
  const e = getComputedStyle(document.documentElement), v = (n: string) => e.getPropertyValue(`--${n}`).trim();
  return { papel: v('disco'), raya: v('raya'), raya2: v('raya2'), texto: v('disco-texto'), calor: v('calor'), frio: v('frio'), banda: v('banda'), hielo: v('hielo'), hielo2: v('hielo2'), brazo: v('brazo') };
}

function empezar(): void {
  motor.empezar(semilla);
  dentro.limpiar(); oficina.limpiar();
  paso = cuenta = 0; fin = false;
  avisos.replaceChildren();
  $('sin-avisos').hidden = false;
  poner(frio, true); poner(senal, true);
  avanzar();
  otro.textContent = 'Otro viaje';
}

function avanzar(): void {
  if (solo) { const e = ejemplo(paso); poner(frio, e.frio); poner(senal, e.senal); }
  const f = motor.avanzar(encendido(frio), encendido(senal));
  paso++;
  dentro.paso = oficina.paso = paso;
  dentro.puntos[f.real[0]] = f.real;
  for (const p of f.llegaron) oficina.puntos[p[0]] = p;
  contar(f);
  if (f.fin) { fin = true; correr(false); }
}

function contar(f: Foto): void {
  texto('hora', reloj(f.hora));
  texto('verdad', margen(f.verdad));
  texto('sabe', margen(f.oficina));
  $('sabe').parentElement!.dataset['estado'] = f.oficina.estado;
  $('verdad').parentElement!.dataset['estado'] = f.verdad.estado;
  texto('guardado', f.guardado === 0 ? 'La caja no tiene nada pendiente.' : `La caja guarda ${f.guardado} ${f.guardado === 1 ? 'lectura' : 'lecturas'} hasta que haya señal.`);
  texto('comun', (f.ultima ? '«Todo en orden»' : '«Fuera de rango»') + (f.ultima === (f.verdad.estado === 'bien') ? '.' : ', y se equivoca.'));
  $('disco-oficina').setAttribute('aria-label', `Disco de lo que sabe la oficina a las ${reloj(f.hora)}: ${f.oficina.sin_datos >= 300 ? `faltan ${duracion(f.oficina.sin_datos)} de lecturas` : 'llegaron todas las lecturas'}.`);
  $('disco-dentro').setAttribute('aria-label', `Disco de lo que pasa dentro del contenedor a las ${reloj(f.hora)}: el aire regresa a ${f.real[2]} grados.`);
  if (f.aviso) {
    const li = document.createElement('li'), t = document.createElement('p'), h = document.createElement('p');
    li.dataset['estado'] = f.aviso.estado;
    h.className = 'cuando'; h.textContent = `Se supo a las ${reloj(f.aviso.supo)}`;
    t.textContent = f.aviso.texto.replaceAll(' del 01/01', '');
    li.append(h, t);
    avisos.prepend(li);
    $('sin-avisos').hidden = true;
  }
}

function correr(si: boolean): void {
  andando = si && !fin;
  pausa.textContent = andando ? 'Pausar' : 'Seguir';
  pausa.disabled = fin;
}

function cuadro(t: number): void {
  const dt = Math.min(0.1, (t - antes) / 1000);
  antes = t;
  let cambio = false;
  if (andando) {
    cuenta += dt * 1000;
    while (cuenta >= RITMO && andando) { cuenta -= RITMO; avanzar(); cambio = true; }
  }
  const prisa = quieto.matches ? 1000 : dt;
  if (oficina.animar(prisa, true) || cambio || t === 0) { oficina.dibujar(); if (cambio) dentro.dibujar(); }
  requestAnimationFrame(cuadro);
}

for (const b of [frio, senal]) {
  b.addEventListener('click', () => {
    solo = false;
    poner(b, !encendido(b));
    if (!fin && !andando) correr(true);
  });
}
pausa.addEventListener('click', () => correr(!andando));
otro.addEventListener('click', () => { semilla++; solo = false; empezar(); correr(true); });
$('ejemplo').addEventListener('click', () => { solo = true; empezar(); correr(true); });
oscuro.addEventListener('change', () => { const t = tintas(); dentro.pintar(t); oficina.pintar(t); });

descargo();
try {
  await new Promise<void>((bien, mal) => {
    const s = document.createElement('script');
    s.src = `${import.meta.env.BASE_URL}wasm_exec.js`;
    s.onload = () => bien(); s.onerror = () => mal(new Error('no cargó wasm_exec.js'));
    document.head.append(s);
  });
  const r = await fetch(`${import.meta.env.BASE_URL}escarcha.wasm`);
  if (!r.ok) throw new Error(`el motor contestó ${r.status}`);
  motor = await arrancar(await r.arrayBuffer());
  await document.fonts.load('600 14px "Hanken Grotesk Variable"');
  dentro = new Disco($<HTMLCanvasElement>('disco-dentro'), tintas());
  oficina = new Disco($<HTMLCanvasElement>('disco-oficina'), tintas());
  empezar();
  dentro.dibujar(); oficina.dibujar();
  for (const b of [frio, senal, pausa, otro, $<HTMLButtonElement>('ejemplo')]) b.disabled = false;
  $('cargando').hidden = true;
  // Espera a que se acepte el descargo para no gastar el viaje detrás de la ventana.
  const dialogo = $<HTMLDialogElement>('descargo');
  if (dialogo.open) {
    const alCerrar = () => {
      if (dialogo.open) return; // Escape lo cierra un instante, pero se vuelve a abrir si no se ha aceptado
      dialogo.removeEventListener('close', alCerrar);
      correr(!quieto.matches);
    };
    dialogo.addEventListener('close', alCerrar);
  }
  correr(!quieto.matches && !dialogo.open);
  requestAnimationFrame(cuadro);
} catch (e) {
  console.error(e);
  $('cargando').textContent = 'No se pudo cargar la demostración. Vuelve a abrir la página o mira el código en GitHub.';
}
document.documentElement.dataset['pasos'] = String(PASOS);
