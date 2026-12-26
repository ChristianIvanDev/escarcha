// Pregunta a Grafana lo mismo que cada panel del tablero y toma una foto. Uso: node revisar-grafana.mjs <foto.png>
import { readFileSync } from 'node:fs';
import { chromium } from '@playwright/test';

const url = process.env.GRAFANA ?? 'http://127.0.0.1:3000';
const usuario = { username: 'admin', password: process.env.CLAVE_GRAFANA };
const auth = `Basic ${Buffer.from(`${usuario.username}:${usuario.password}`).toString('base64')}`;
const tablero = JSON.parse(readFileSync('../grafana/tableros/viajes.json', 'utf8'));
let mal = 0;
for (const p of tablero.panels) {
  const q = { ...p.targets[0], rawSql: p.targets[0].rawSql.replaceAll('$caja', 'caja-2') };
  const r = await fetch(`${url}/api/ds/query`, {
    method: 'POST', headers: { authorization: auth, 'content-type': 'application/json' },
    body: JSON.stringify({ queries: [q], from: 'now-3d', to: 'now' }),
  });
  const { results } = await r.json();
  const filas = results?.A?.frames?.reduce((n, f) => n + (f.data.values[0]?.length ?? 0), 0) ?? 0;
  if (!r.ok || results?.A?.error || filas === 0) mal++;
  console.log(`${p.title}: ${filas} filas ${results?.A?.error ?? ''}`);
}
const n = await chromium.launch();
const pagina = await n.newPage({ viewport: { width: 1440, height: 1330 }, extraHTTPHeaders: { authorization: auth } });
await pagina.goto(`${url}/d/viajes?kiosk&var-caja=caja-2&theme=light`);
await pagina.getByText('Qué pasó y qué no se sabe').waitFor({ timeout: 60_000 });
await pagina.waitForTimeout(6000);
await pagina.screenshot({ path: process.argv[2] ?? 'grafana.png' });
await n.close();
process.exit(mal ? 1 : 0);
