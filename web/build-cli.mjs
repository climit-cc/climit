import fs from 'node:fs/promises';
import path from 'node:path';
import {execFileSync} from 'node:child_process';
import {buildSite} from './build.mjs';

const [sourceArg, definition] = process.argv.slice(2);
if (!sourceArg || !definition) throw new Error('Usage: build-cli.mjs WEB_DIRECTORY DEFINITION');
const root = process.cwd();
const source = path.resolve(sourceArg);
const cache = path.join(root, '.cache/web');
const go = (args, env = {}) => execFileSync('go', args, {
  cwd: root, encoding: 'utf8', env: {...process.env, ...env},
});
const workspace = go(['env', 'GOWORK']).trim();
const directories = workspace && workspace !== 'off'
  ? JSON.parse(go(['work', 'edit', '-json'])).Use.map(module => path.resolve(path.dirname(workspace), module.DiskPath))
  : [path.dirname(go(['env', 'GOMOD']).trim())];
const page = JSON.parse(go(['run', 'github.com/climit-cc/climit/cmd/site-config', definition]));
let repositoryURL = page.repositoryURL || '';
try {
  const remote = execFileSync('git', ['remote', 'get-url', 'origin'], {cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore']}).trim();
  const match = /^(?:git@github\.com:|https:\/\/github\.com\/|ssh:\/\/git@github\.com\/)([\w.-]+)\/([\w.-]+?)(?:\.git)?\/?$/.exec(remote);
  if (match) repositoryURL = `https://github.com/${match[1]}/${match[2]}`;
} catch {}

page.help = (await fs.readFile(path.join(source, 'help.html'), 'utf8')).trimEnd();
await buildSite({root, source, cache, go, workspace, directories, repositoryURL, page});
