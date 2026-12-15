import fs from 'node:fs/promises';
import path from 'node:path';

const [demo, site] = process.argv.slice(2);
await fs.mkdir(path.dirname(site), {recursive: true});
const staging = await fs.mkdtemp(path.join(path.dirname(site), 'build-'));
try {
  await fs.cp(new URL('../www/', import.meta.url), staging, {recursive: true});
  await fs.cp(demo, path.join(staging, 'tui'), {recursive: true});
  await fs.writeFile(path.join(staging, '.nojekyll'), '');
  await fs.chmod(staging, 0o755);
  await fs.rm(site, {recursive: true, force: true});
  await fs.rename(staging, site);
} finally {
  await fs.rm(staging, {recursive: true, force: true});
}
