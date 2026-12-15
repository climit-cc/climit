import http from 'node:http';
import fs from 'node:fs/promises';
import path from 'node:path';
const root = path.resolve(process.env.WEB_SITE_DIR || '.cache/web/site');
const host = process.env.HOST || '127.0.0.1';
const port = Number(process.env.PORT || 8000);
const types = {'.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.wasm': 'application/wasm', '.txt': 'text/plain', '.png': 'image/png'};
const server = http.createServer(async (req, res) => {
  try {
    if (!['GET', 'HEAD'].includes(req.method)) {res.writeHead(405).end(); return;}
    const url = new URL(req.url, 'http://localhost');
    let name = decodeURIComponent(url.pathname);
    // The test prefix exercises the same assets below a Pages project path.
    const prefix = process.env.TEST_SUBPATH;
    if (prefix && name.startsWith(prefix + '/')) name = name.slice(prefix.length);
    if (name.endsWith('/')) name += 'index.html';
    const file = path.resolve(root, '.' + name);
    if (!file.startsWith(root + path.sep)) {res.writeHead(403).end(); return;}
    const real = await fs.realpath(file);
    if (!real.startsWith(root + path.sep)) {res.writeHead(403).end(); return;}
    const data = await fs.readFile(real);
    res.writeHead(200, {'Content-Type': types[path.extname(file)] || 'application/octet-stream', 'Cache-Control': 'no-store'});
    res.end(req.method === 'HEAD' ? undefined : data);
  } catch {res.writeHead(404).end('Not found');}
});
server.on('error', error => {console.error(error.message); process.exitCode = 1;});
server.listen(port, host, () => console.log(`Serving http://${host}:${port}`));
