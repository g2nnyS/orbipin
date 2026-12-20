#!/usr/bin/env node
// Deploy an example program to an OrbiPin server.
// Usage:
//   node examples/deploy.mjs campus-schedule --config '{"courses":[...]}'
// Requires Node.js 18+.

import { readFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = dirname(fileURLToPath(import.meta.url));

function usage() {
  console.error("Usage: node examples/deploy.mjs <example> [--config <json>] [--base <url>]");
  process.exit(1);
}

const args = process.argv.slice(2);
const name = args[0];
if (!name || !/^[a-z][a-z0-9-]+$/.test(name)) usage();

let configJson = null;
let base = process.env.ORBIPIN_URL || "https://orbipin.oines.dev";
const token = process.env.ORBIPIN_TOKEN || "";
for (let i = 1; i < args.length; i++) {
  if (args[i] === "--config") configJson = args[++i];
  else if (args[i] === "--base") base = args[++i];
  else usage();
}
if (!token) {
  console.error("Missing token: set ORBIPIN_TOKEN");
  process.exit(1);
}
const endpoint = new URL(base);
if (endpoint.protocol !== "https:" &&
    !(endpoint.protocol === "http:" && ["127.0.0.1", "localhost", "[::1]"].includes(endpoint.hostname))) {
  throw new Error("Use HTTPS or a loopback server.");
}
if (endpoint.username || endpoint.password || endpoint.search || endpoint.hash || endpoint.pathname !== "/") usage();
base = endpoint.origin;

const exampleDir = join(__dirname, name);
const manifest = JSON.parse(await readFile(join(exampleDir, "manifest.json"), "utf8"));
const source = await readFile(join(exampleDir, manifest.sourceFile || "program.js"), "utf8");

async function request(path, options = {}) {
  const res = await fetch(base + path, {
    method: options.method || "GET",
    redirect: "error",
    headers: {
      "User-Agent": "OrbiPin-Examples/1.0",
      Authorization: `Bearer ${token}`,
      ...(options.body !== undefined ? { "Content-Type": "application/json" } : {}),
    },
    body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
  });
  const text = await res.text();
  let json = null;
  try {
    json = text ? JSON.parse(text) : null;
  } catch {
    json = null;
  }
  if (!res.ok) {
    const message = json?.error?.message || text || `HTTP ${res.status}`;
    throw new Error(`${options.method || "GET"} ${path}: ${res.status} ${message}`);
  }
  return json;
}

const payload = {
  name: manifest.name,
  source,
  permissions: manifest.permissions,
  triggers: manifest.triggers,
};

const list = await request("/api/v1/programs");
const existing = (list.programs || []).find((p) => p.name === manifest.name);
let program;
if (existing) {
  program = await request(`/api/v1/programs/${existing.id}`, { method: "PUT", body: { ...payload, expectedUpdatedAt: existing.updatedAt } });
  console.log(`Updated ${manifest.name} (${program.id}) v${program.latestVersion}`);
} else {
  program = await request("/api/v1/programs", { method: "POST", body: payload });
  console.log(`Created ${manifest.name} (${program.id}) v${program.latestVersion}`);
}

if (configJson) {
  const config = JSON.parse(configJson);
  const result = await request(`/api/v1/programs/${program.id}/run`, {
    method: "POST",
    body: { payload: { config } },
  });
  console.log(`Config queued (job ${result.jobId})`);
} else {
  const result = await request(`/api/v1/programs/${program.id}/run`, { method: "POST", body: {} });
  console.log(`Run queued (job ${result.jobId})`);
}

console.log(`Events: ${base}/api/v1/events?programId=${program.id}&limit=20`);
