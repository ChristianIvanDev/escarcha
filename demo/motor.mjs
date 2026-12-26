import { execFileSync } from 'node:child_process';
import { copyFileSync, mkdirSync, statSync } from 'node:fs';
import { join } from 'node:path';

const aqui = import.meta.dirname;
mkdirSync(join(aqui, 'public'), { recursive: true });
execFileSync('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', 'public/escarcha.wasm', './motor'],
  { cwd: aqui, env: { ...process.env, GOOS: 'js', GOARCH: 'wasm' }, stdio: 'inherit' });
const raiz = execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim();
copyFileSync(join(raiz, 'lib/wasm/wasm_exec.js'), join(aqui, 'public/wasm_exec.js'));
console.log(`motor: ${Math.round(statSync(join(aqui, 'public/escarcha.wasm')).size / 1024)} kB`);
