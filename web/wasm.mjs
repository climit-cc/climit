import fs from 'node:fs/promises';
import path from 'node:path';

async function writableDirectories(dir) {
  try {await fs.chmod(dir, 0o755);} catch (error) {if (error.code === 'ENOENT') return; throw error;}
  for (const entry of await fs.readdir(dir, {withFileTypes: true})) {
    if (entry.isDirectory()) await writableDirectories(path.join(dir, entry.name));
  }
}
// Supply the application's Go workspace and its module directories.
export async function wasmWorkspace(go, cache, workspace, directories) {
  const replacements = [];
  for (const [module, addition] of [
    ['charm.land/bubbletea/v2', 'tty_js.go'],
    ['github.com/atotto/clipboard', 'clipboard_js.go'],
  ]) {
    const info = JSON.parse(go(['list', '-m', '-json', module], {GOWORK: workspace}));
    const target = path.join(cache, 'deps', `${path.basename(module)}-${info.Version}`);
    await writableDirectories(target);
    await fs.rm(target, {recursive: true, force: true});
    await fs.cp(info.Dir, target, {recursive: true});
    await writableDirectories(target);
    await fs.copyFile(path.join(import.meta.dirname, 'compat', addition + '.in'), path.join(target, addition));
    replacements.push(`replace ${module} => ${JSON.stringify(target)}`);
  }
  const version = go(['env', 'GOVERSION']).trim().replace(/^go/, '');
  const work = path.join(cache, 'go.work');
  const uses = directories.map(dir => JSON.stringify(dir)).join('\n');
  await fs.writeFile(work, `go ${version}\nuse (\n${uses}\n)\n${replacements.join('\n')}\n`);
  return work;
}
