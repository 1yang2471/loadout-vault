// Revoke-code tests: the token is shown once, KV stores only its hash, and
// DELETE only works for a matching token on this gallery's entries.
import test from "node:test";
import assert from "node:assert/strict";

import { issueRevokeToken, hashRevokeToken } from "../functions/revoke.js";
import { onRequestDelete } from "../functions/api/snapshots/[id].js";

function fakeStore(metadata) {
  const calls = { deleted: [], reads: [] };
  return {
    calls,
    store: {
      getWithMetadata: async (key, type) => {
        calls.reads.push({ key, type });
        if (!metadata) return { value: null, metadata: null };
        return { value: {}, metadata };
      },
      delete: async (key) => { calls.deleted.push(key); },
    },
  };
}

function request(id, token) {
  const headers = new Headers();
  if (token) headers.set("X-Revoke-Token", token);
  return new Request(`https://gallery.local/api/snapshots/${id}`, { method: "DELETE", headers });
}

async function contextFor(id, token, metadata) {
  const fake = fakeStore(metadata);
  const response = await onRequestDelete({
    params: { id },
    env: { SNAPSHOTS: fake.store },
    request: request(id, token),
  });
  return { response, ...fake };
}

test("issueRevokeToken returns a url-safe token and its SHA-256 only", async () => {
  const a = await issueRevokeToken();
  const b = await issueRevokeToken();
  assert.match(a.token, /^[A-Za-z0-9_-]{40,}$/);
  assert.match(a.hash, /^[0-9a-f]{64}$/);
  assert.notEqual(a.token, b.token);
  assert.notEqual(a.hash, b.hash);
  assert.equal(await hashRevokeToken(a.token), a.hash);
});

test("DELETE with the matching token removes the KV entry", async () => {
  const { token, hash } = await issueRevokeToken();
  const { response, calls } = await contextFor("02abc-def", token, { revokeHash: hash });
  assert.equal(response.status, 200);
  assert.deepEqual(await response.json(), { ok: true });
  assert.deepEqual(calls.deleted, ["snapshots/02abc-def.lvs"]);
  assert.equal(calls.reads[0].type, "stream", "the archive is not buffered just to read metadata");
});

test("DELETE rejects a wrong token without deleting", async () => {
  const { hash } = await issueRevokeToken();
  const { response, calls } = await contextFor("02abc-def", "wrong-token", { revokeHash: hash });
  assert.equal(response.status, 403);
  assert.deepEqual(calls.deleted, []);
});

test("DELETE rejects a missing token and a missing entry", async () => {
  const missing = await contextFor("02abc-def", "", { revokeHash: "a".repeat(64) });
  assert.equal(missing.response.status, 401);
  const absent = await contextFor("02abc-def", "something", null);
  assert.equal(absent.response.status, 404);
});

test("legacy uploads without a revoke hash cannot be deleted", async () => {
  const { response, calls } = await contextFor("02abc-def", "something", {});
  assert.equal(response.status, 403);
  assert.deepEqual(calls.deleted, []);
});

test("DELETE rejects an unsafe id before touching KV", async () => {
  const { response, calls } = await contextFor("../admin", "token", { revokeHash: "a".repeat(64) });
  assert.equal(response.status, 400);
  assert.deepEqual(calls.reads, []);
});