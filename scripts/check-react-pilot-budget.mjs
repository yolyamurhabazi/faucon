import { gzipSync } from 'node:zlib';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const manifestPath = resolve('public/build/manifest.json');
const manifest = JSON.parse(readFileSync(manifestPath, 'utf8'));
const inertiaEntry = 'resources/js/inertia/app.tsx';
const homeEntry = 'resources/js/react-home/app.tsx';
const inertiaBudgetKb = Number(process.env.REACT_PILOT_BUDGET_KB_GZIP || 150);
const homeBudgetKb = Number(process.env.REACT_HOME_BUDGET_KB_GZIP || 180);
const pageBudgetKb = Number(process.env.REACT_PAGE_BUDGET_KB_GZIP || 80);

function collect(name, visited = new Set(), includeDynamic = true) {
    if (visited.has(name) || !manifest[name]) return 0;
    visited.add(name);
    const item = manifest[name];
    const ownBytes = gzipSync(readFileSync(resolve('public/build', item.file))).byteLength;
    const imports = [...(item.imports || []), ...(includeDynamic ? item.dynamicImports || [] : [])];
    return ownBytes + imports.reduce((total, imported) => total + collect(imported, visited, includeDynamic), 0);
}

function verify(label, bytes, budgetKb) {
    const gzipKb = bytes / 1024;
    console.log(`${label}: ${gzipKb.toFixed(2)} KiB gzip / ${budgetKb} KiB budget`);
    if (gzipKb > budgetKb) process.exitCode = 1;
}

verify('React/Inertia workspace', collect(inertiaEntry), inertiaBudgetKb);
verify('React home feed', collect(homeEntry), homeBudgetKb);

for (const [name, item] of Object.entries(manifest)) {
    if (!name.startsWith('resources/js/inertia/pages/') || !item.file) continue;
    verify(`Page ${name.split('/').pop()}`, gzipSync(readFileSync(resolve('public/build', item.file))).byteLength, pageBudgetKb);
}
