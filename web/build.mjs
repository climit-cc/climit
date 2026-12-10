import {createHash} from 'node:crypto';
import fs from 'node:fs/promises';
import path from 'node:path';
import {wasmWorkspace} from './wasm.mjs';

// Build a static site for an application with Go ui and worker entry points.
export async function buildSite({root, source, cache, go, workspace, directories, repositoryURL, page, processor, license = path.join(root, 'LICENSE')}) {
  const tuiSource = import.meta.dirname;
  const site = path.join(cache, 'site');
  await fs.mkdir(cache, {recursive: true});
  const work = await wasmWorkspace(go, cache, workspace, directories);
  // Build in a staging directory; never serve or publish partial artifacts.
  const staging = await fs.mkdtemp(path.join(cache, 'build-'));
  try {
    if (processor) {
      await fs.copyFile(processor.wasm, path.join(staging, 'worker.wasm'));
      await fs.copyFile(processor.support, path.join(staging, 'worker-support.js'));
    }
    for (const entry of processor ? ['ui'] : ['ui', 'worker']) {
      go(['build', '-trimpath', '-ldflags=-s -w', '-o', path.join(staging, `${entry}.wasm`),
        path.join(source, entry)], {GOWORK: work, GOOS: 'js', GOARCH: 'wasm'});
    }
    const goroot = go(['env', 'GOROOT']).trim();
    await fs.copyFile(path.join(goroot, 'lib/wasm/wasm_exec.js'), path.join(staging, 'wasm_exec.js'));
    const {build} = await import(path.join(cache, 'node_modules/esbuild/lib/main.js'));
    await build({entryPoints: {app: path.join(tuiSource, 'app.js'), worker: processor?.entry || path.join(tuiSource, 'worker.js')},
      bundle: true, format: 'esm', define: {__BUILD_ID__: JSON.stringify('__CLI_BUILD_ID__'), __REPOSITORY_URL__: JSON.stringify(repositoryURL), __RESERVED_KEYS__: JSON.stringify(page.reservedKeys || []), __IGNORED_KEYS__: JSON.stringify(page.ignoredKeys || []), __CONTROL_KEYS__: JSON.stringify(page.controlKeys || []), __APP_LANGUAGE__: JSON.stringify(page.language), __APP_NAME__: JSON.stringify(page.appName), __APP_BRIDGE__: JSON.stringify(page.bridge), __APP_GUIDE__: JSON.stringify(page.guideTitle)}, outdir: staging, minify: true,
      nodePaths: [path.join(cache, 'node_modules')], legalComments: 'linked'});
    const template = await fs.readFile(path.join(tuiSource, 'index.html'), 'utf8');
    await fs.writeFile(path.join(staging, 'index.html'),
      template.replace(/{{(\w+)}}/g, (_, key) => page[key]));
    await fs.copyFile(path.join(tuiSource, 'style.css'), path.join(staging, 'style.css'));
    const notices = [await fs.readFile(license, 'utf8')];
    const entries = await fs.readdir(path.join(cache, 'node_modules'), {withFileTypes: true});
    const packages = [];
    for (const entry of entries) {
      if (entry.name.startsWith('.')) continue;
      const dir = path.join(cache, 'node_modules', entry.name);
      if (entry.name.startsWith('@')) {
        for (const child of await fs.readdir(dir)) packages.push(path.join(dir, child));
      } else packages.push(dir);
    }
    for (const dir of packages) {
      for (const name of await fs.readdir(dir)) {
        if (/^licen[cs]e(?:\.|$)/i.test(name)) {
          const file = path.join(dir, name);
          if ((await fs.stat(file)).isFile()) notices.push(`${path.basename(dir)}\n${await fs.readFile(file, 'utf8')}`);
        }
      }
    }
    // Include Go dependency licenses, including the browser compatibility copies.
    const modules = go(['list', '-m', '-json', 'all'], {GOWORK: workspace});
    for (const chunk of modules.split(/\n(?=\{)/)) {
      const info = JSON.parse(chunk);
      if (!info.Dir || info.Main) continue;
      for (const name of await fs.readdir(info.Dir)) {
        if (/^licen[cs]e(?:\.|$)/i.test(name)) {
          const file = path.join(info.Dir, name);
          if ((await fs.stat(file)).isFile()) notices.push(`${info.Path}\n${await fs.readFile(file, 'utf8')}`);
        }
      }
    }
    await fs.writeFile(path.join(staging, 'LICENSES.txt'), notices.join('\n\n'));
    await fs.writeFile(path.join(staging, '.nojekyll'), '');
    // All runtime requests carry a deterministic version for this exact build.
    const hash = createHash('sha256');
    for (const name of (await fs.readdir(staging)).sort()) {
      hash.update(name); hash.update(await fs.readFile(path.join(staging, name)));
    }
    const buildID = hash.digest('hex').slice(0, 20);
    for (const name of ['app.js', 'worker.js']) {
      const file = path.join(staging, name);
      await fs.writeFile(file, (await fs.readFile(file, 'utf8')).replaceAll('__CLI_BUILD_ID__', buildID));
    }
    const html = path.join(staging, 'index.html');
    await fs.writeFile(html, (await fs.readFile(html, 'utf8')).replace(/(\.\/(?:app\.css|style\.css|wasm_exec\.js|app\.js))"/g, `$1?v=${buildID}"`));
    await fs.rm(site, {recursive: true, force: true});
    await fs.rename(staging, site);
    console.log(`Built ${site}`);
  } finally {
    await fs.rm(staging, {recursive: true, force: true});
  }
}
