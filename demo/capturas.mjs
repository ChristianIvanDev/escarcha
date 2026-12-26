// Capturas para el README y la vista previa. Primero `npm run build`; luego `node capturas.mjs [carpeta]`.
import { spawn } from 'node:child_process';
import { chromium } from '@playwright/test';

const carpeta = process.argv[2] ?? '../docs';
const servidor = spawn(process.execPath, ['node_modules/http-server/bin/http-server', 'dist', '-a', '127.0.0.1', '-p', '4383', '-c-1', '-s']);
const n = await chromium.launch({ channel: 'chrome' });
const foto = async (nombre, ancho, alto, colorScheme, preparar, opciones = {}) => {
  const p = await (await n.newContext({ bypassCSP: true, viewport: { width: ancho, height: alto }, colorScheme })).newPage();
  await p.addInitScript(() => localStorage.setItem('escarcha:descargo:v1', 'si'));
  await p.goto('http://127.0.0.1:4383/', { waitUntil: 'networkidle' });
  await p.waitForTimeout(28500);
  await preparar?.(p);
  await p.screenshot({ path: nombre, ...opciones });
};
try {
  await new Promise((r) => setTimeout(r, 700));
  await Promise.all([
    foto(`${carpeta}/demo.png`, 1280, 1190, 'light'),
    foto('public/og.png', 1200, 630, 'light', (p) => p.addStyleTag({ content: '.barra a:last-child,.clave,.mando button:not([role=switch]),.inicio p,.discos section>p{display:none!important}.inicio{padding-block:0 1rem!important;grid-template-columns:1fr!important}h1{font-size:4.6rem!important}.caja{width:21rem!important}.discos{margin-top:.6rem!important}' })),
    ...(process.argv[3] ? [
      foto(`${carpeta}/larga.png`, 1280, 900, 'light', null, { fullPage: true }),
      foto(`${carpeta}/movil.png`, 390, 844, 'light', null, { fullPage: true }),
      foto(`${carpeta}/oscura.png`, 1280, 900, 'dark', null, { fullPage: true }),
    ] : []),
  ]);
} finally {
  await n.close();
  servidor.kill();
}
