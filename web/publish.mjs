import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import {execFileSync, spawnSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';

export function pagesURL(remote, cname = '') {
  if (cname.trim()) return `https://${cname.trim()}/`;
  const match = /^(?:git@github\.com:|https:\/\/github\.com\/|ssh:\/\/git@github\.com\/)([\w.-]+)\/([\w.-]+?)(?:\.git)?\/?$/.exec(remote);
  if (!match) return '';
  const [, owner, repo] = match;
  return `https://${owner.toLowerCase()}.github.io/${repo.toLowerCase() === `${owner.toLowerCase()}.github.io` ? '' : repo + '/'}`;
}

export async function publish({root, site, remote = 'origin', subpath = ''}) {
  const git = (cwd, args, env = {}) => execFileSync('git', args, {
    cwd, encoding: 'utf8', env: {...process.env, ...env},
  }).trim();
  if (subpath && !/^[a-z0-9][a-z0-9-]*$/i.test(subpath)) throw new Error('Invalid Pages subdirectory');
  for (const name of ['index.html', '.nojekyll']) await fs.access(path.join(site, name));
  for (const name of ['index.html', 'ui.wasm', 'worker.wasm']) await fs.access(path.join(site, subpath, name));
  const url = git(root, ['remote', 'get-url', remote]);
  // Resolve identities in the source repository, including environment and
  // conditional configuration, before entering the temporary checkout.
  const identity = {};
  for (const role of ['AUTHOR', 'COMMITTER']) {
    const value = git(root, ['var', `GIT_${role}_IDENT`]);
    const match = /^(.*) <([^>]*)> \d+ [+-]\d{4}$/.exec(value);
    if (!match) throw new Error(`Cannot parse Git ${role.toLowerCase()} identity`);
    identity[`GIT_${role}_NAME`] = match[1];
    identity[`GIT_${role}_EMAIL`] = match[2];
  }
  const check = spawnSync('git', ['ls-remote', '--exit-code', '--heads', url, 'refs/heads/gh-pages'], {encoding: 'utf8'});
  if (check.status !== 0 && check.status !== 2) throw new Error(`Cannot inspect Pages branch: ${check.stderr}`);
  const directory = await fs.mkdtemp(path.join(os.tmpdir(), 'cli-pages-'));
  try {
    git(directory, ['init', '-q']);
    git(directory, ['remote', 'add', 'destination', url]);
    if (check.status === 0) {
      git(directory, ['fetch', '-q', 'destination', 'refs/heads/gh-pages']);
      git(directory, ['checkout', '-q', '--detach', 'FETCH_HEAD']);
    } else git(directory, ['checkout', '-q', '--orphan', 'gh-pages']);
    const previousFiles = await fs.readdir(directory);
    for (const name of previousFiles) {
      if (name !== '.git' && name !== 'CNAME') await fs.rm(path.join(directory, name), {recursive: true, force: true});
    }
    // A static build never contains credentials, sessions, or source files.
    async function copyArtifacts(source, target) {
      for (const name of await fs.readdir(source)) {
        if (name === '.git') {
          throw new Error(`Unexpected build artifact: ${name}`);
        }
        const file = path.join(source, name);
        const destination = path.join(target, name);
        const stat = await fs.lstat(file);
        if (source === site && name === 'CNAME') {
          if (!stat.isFile()) throw new Error('Expected a regular CNAME file');
          if (previousFiles.includes(name)) continue;
        }
        if (stat.isDirectory()) {
          await fs.mkdir(destination);
          await copyArtifacts(file, destination);
        } else if (stat.isFile()) {
          await fs.copyFile(file, destination);
        } else {
          throw new Error(`Expected a regular build artifact: ${name}`);
        }
      }
    }
    await copyArtifacts(site, directory);
    let cname = '';
    try {cname = await fs.readFile(path.join(directory, 'CNAME'), 'utf8');}
    catch (error) {if (error.code !== 'ENOENT') throw error;}
    const baseURL = pagesURL(url, cname);
    const publishedURL = baseURL && subpath ? new URL(subpath + '/', baseURL).href : baseURL;
    const report = message => publishedURL ? `${message}\n${publishedURL}` : message;
    git(directory, ['add', '--all']);
    if (!git(directory, ['diff', '--cached', '--name-only'])) return report('Site is unchanged');
    const revision = git(root, ['rev-parse', '--short', 'HEAD']);
    git(directory, ['commit', '-q', '-m', 'Publish browser CLI site', '-m',
      `Publish the static browser build from source ${revision}.\nPreserve the Pages history and custom domain configuration.`], identity);
    // Normal fast-forward publication rejects concurrent updates.
    git(directory, ['push', 'destination', 'HEAD:refs/heads/gh-pages']);
    return report(`Published ${git(directory, ['rev-parse', '--short', 'HEAD'])} to ${remote}/gh-pages`);
  } finally {await fs.rm(directory, {recursive: true, force: true});}
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const root = process.cwd();
  const site = path.resolve(root, process.argv[2] || '.cache/web/site');
  try {console.log(await publish({root, site, remote: process.env.PAGES_REMOTE || 'origin', subpath: process.env.PAGES_SUBPATH}));}
  catch (error) {console.error(error.message); process.exitCode = 1;}
}
