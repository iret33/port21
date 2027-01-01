// A small throwaway WebDAV server for App Review. It holds sample files only,
// is not part of the app, and should be deleted after the review.
// Writes never replace a file: PUT and MKCOL refuse an existing name and MOVE
// refuses an existing target.
import { DurableObject } from "cloudflare:workers";

const ROOT = "/files";
const MAX_FILE = 10 * 1024 * 1024;
const MAX_TOTAL = 100 * 1024 * 1024;
const MAX_ENTRIES = 300;
const CHUNK = 1024 * 1024;
const SEED = [
  ["Projects"],
  ["Photos"],
  ["Projects/Garden plan.txt", "Raised beds along the south wall.\nOrder soil in March.\n"],
  ["Budget.csv", "Month,Income,Costs\nJanuary,4200,3100\nFebruary,4200,2950\nMarch,4350,3225\n"],
  ["README.txt", "Welcome to the port21 sample server.\nYou can download, upload, rename and edit files here.\nEverything on this server is sample data.\n"],
];

const reply = (status, body = null, headers = {}) => new Response(body, { status, headers });
const esc = (s) => s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
const parent = (p) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "");

// Returns the path below ROOT without slashes at either end, or null.
function inside(pathname) {
  let p;
  try {
    p = decodeURIComponent(pathname);
  } catch {
    return null;
  }
  if (p !== ROOT && !p.startsWith(ROOT + "/")) return null;
  p = p.slice(ROOT.length).replace(/^\/+|\/+$/g, "");
  if (p.length > 500 || /[\0-\x1f\\]/.test(p)) return null;
  if (p && p.split("/").some((v) => !v || v === "." || v === "..")) return null;
  return p;
}

async function same(a, b) {
  const h = (v) => crypto.subtle.digest("SHA-256", new TextEncoder().encode(v));
  return crypto.subtle.timingSafeEqual(await h(a), await h(b));
}

export default {
  async fetch(request, env) {
    const login = "Basic " + btoa(`${env.REVIEW_USER}:${env.REVIEW_PASSWORD}`);
    const given = request.headers.get("Authorization") || "";
    if (!env.REVIEW_PASSWORD || !(await same(given, login)))
      return reply(401, null, { "WWW-Authenticate": 'Basic realm="port21 sample server"' });
    return env.FILES.get(env.FILES.idFromName("review")).fetch(request);
  },
};

export class Files extends DurableObject {
  constructor(ctx, env) {
    super(ctx, env);
    this.sql = ctx.storage.sql;
    ctx.storage.transactionSync(() => {
      this.sql.exec("CREATE TABLE IF NOT EXISTS entry (path TEXT PRIMARY KEY, parent TEXT, dir INTEGER, size INTEGER, time INTEGER, id TEXT)");
      this.sql.exec("CREATE TABLE IF NOT EXISTS chunk (id TEXT, n INTEGER, data BLOB, PRIMARY KEY (id, n))");
      if (this.totals().n) return;
      for (const [p, text] of SEED)
        this.add(p, text === undefined ? null : [new TextEncoder().encode(text)]);
    });
  }
  totals() {
    return this.sql.exec("SELECT COUNT(*) AS n, COALESCE(SUM(size), 0) AS size FROM entry").one();
  }
  find(p) {
    if (!p) return { path: "", dir: 1, size: 0, time: 0 };
    return this.sql.exec("SELECT * FROM entry WHERE path = ?", p).toArray()[0];
  }
  add(p, parts) {
    const id = crypto.randomUUID();
    const size = parts ? parts.reduce((n, v) => n + v.byteLength, 0) : 0;
    this.sql.exec("INSERT INTO entry VALUES (?, ?, ?, ?, ?, ?)", p, parent(p), parts ? 0 : 1, size, Date.now(), id);
    (parts || []).forEach((v, n) => this.sql.exec("INSERT INTO chunk VALUES (?, ?, ?)", id, n, v));
  }
  async fetch(request) {
    const p = inside(new URL(request.url).pathname);
    if (p === null) return reply(404);
    const entry = this.find(p);
    switch (request.method) {
      case "OPTIONS":
        return reply(200, null, { DAV: "1", Allow: "OPTIONS, PROPFIND, GET, HEAD, PUT, MKCOL, MOVE" });
      case "PROPFIND": {
        if (!entry) return reply(404);
        const rows = entry.dir && request.headers.get("Depth") !== "0"
          ? this.sql.exec("SELECT * FROM entry WHERE parent = ? ORDER BY path", p).toArray()
          : [];
        const xml = [entry, ...rows].map((e) => {
          const href = [ROOT.slice(1), ...(e.path ? e.path.split("/") : [])].map(encodeURIComponent).join("/");
          return `<D:response><D:href>/${esc(href)}${e.dir ? "/" : ""}</D:href><D:propstat><D:prop><D:resourcetype>${e.dir ? "<D:collection/>" : ""}</D:resourcetype><D:getcontentlength>${e.size}</D:getcontentlength><D:getlastmodified>${new Date(e.time).toUTCString()}</D:getlastmodified></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`;
        });
        return reply(207, `<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:">${xml.join("")}</D:multistatus>`, { "Content-Type": "application/xml; charset=utf-8" });
      }
      case "HEAD":
      case "GET": {
        if (!entry || entry.dir) return reply(404);
        const body = new Uint8Array(entry.size);
        let at = 0;
        if (request.method === "GET")
          for (const row of this.sql.exec("SELECT data FROM chunk WHERE id = ? ORDER BY n", entry.id)) {
            body.set(new Uint8Array(row.data), at);
            at += row.data.byteLength;
          }
        return reply(200, request.method === "GET" ? body : null, {
          "Content-Type": "application/octet-stream",
          "Content-Length": String(entry.size),
          "Content-Disposition": "attachment",
          "Cache-Control": "no-store, no-transform",
          "X-Content-Type-Options": "nosniff",
        });
      }
      case "PUT": {
        if (entry) return reply(412);
        if (Number(request.headers.get("Content-Length") || 0) > MAX_FILE) return reply(413);
        const parts = [];
        let size = 0;
        if (request.body)
          for await (const piece of request.body) {
            size += piece.byteLength;
            if (size > MAX_FILE) return reply(413);
            for (let i = 0; i < piece.byteLength; i += CHUNK) parts.push(piece.slice(i, i + CHUNK));
          }
        // Join small network pieces so a file uses few rows.
        const all = new Uint8Array(size);
        let at = 0;
        for (const v of parts) {
          all.set(v, at);
          at += v.byteLength;
        }
        const rows = [];
        for (let i = 0; i < size; i += CHUNK) rows.push(all.slice(i, i + CHUNK));
        // Other requests can run while the body arrives, so check again here.
        return this.ctx.storage.transactionSync(() => this.create(p, rows, size));
      }
      case "MKCOL":
        return this.ctx.storage.transactionSync(() => (this.find(p) ? reply(405) : this.create(p, null, 0)));
      case "MOVE": {
        let to = null;
        try {
          to = inside(new URL(request.headers.get("Destination")).pathname);
        } catch {}
        if (!entry || !p || !to || (to + "/").startsWith(p + "/") && to !== p) return reply(400);
        return this.ctx.storage.transactionSync(() => {
          if (this.find(to)) return reply(412);
          if (!this.find(parent(to))?.dir) return reply(409);
          const inner = this.sql.exec("SELECT path FROM entry WHERE substr(path, 1, ?) = ?", p.length + 1, p + "/").toArray();
          for (const old of [p, ...inner.map((v) => v.path)]) {
            const next = to + old.slice(p.length);
            this.sql.exec("UPDATE entry SET path = ?, parent = ? WHERE path = ?", next, parent(next), old);
          }
          return reply(201);
        });
      }
      default:
        return reply(405);
    }
  }
  create(p, rows, size) {
    if (!p || this.find(p)) return reply(412);
    if (!this.find(parent(p))?.dir) return reply(409);
    const t = this.totals();
    if (t.n >= MAX_ENTRIES || t.size + size > MAX_TOTAL) return reply(507);
    this.add(p, rows);
    return reply(201);
  }
}
