import assert from 'node:assert/strict';
import test from 'node:test';
import { deleteAllEntities, deleteMatchingEntities, deleteEntity, deleteSelectedEntities, patchEntity, readURL } from '../src/api/client.ts';

test('list URLs preserve the default namespace and opaque cursor', () => {
  const url = new URL(readURL('/entities', {
    namespace: '',
    kind: 'Name & Type',
    sort: '-Rank',
    direction: 'desc',
    cursor: 'id=+/&',
  }), 'http://127.0.0.1');

  assert.equal(url.pathname, '/api/entities');
  assert.deepEqual(Object.fromEntries(url.searchParams), {
    namespace: '',
    kind: 'Name & Type',
    sort: '-Rank',
    direction: 'desc',
    cursor: 'id=+/&',
  });
  assert.equal(readURL('/status'), '/api/status');
});

test('save sends typed changes against the opaque entity key', async context => {
  const url = readURL('/entity', { namespace: '', kind: 'Item & Type', key: 'id=+/&' });
  const changes = [{ name: 'count', value: '9223372036854775807' }, { name: 'enabled', value: false }];
  const fetch = context.mock.method(globalThis, 'fetch', async () =>
    Response.json({ error: { message: 'Property type changed.' } }, { status: 400 }),
  );

  await assert.rejects(patchEntity(url, { changes }), /Property type changed/);
  assert.deepEqual(Object.fromEntries(new URL(url, 'http://127.0.0.1').searchParams), {
    namespace: '', kind: 'Item & Type', key: 'id=+/&',
  });
  assert.deepEqual(fetch.mock.calls[0].arguments, [url, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ changes }),
  }]);
});

test('deletion sends scoped requests and accepts bodyless success', async context => {
  const fetch = context.mock.method(globalThis, 'fetch', async () => new Response(null, { status: 204 }));
  const kind = 'Item & Type';
  const key = 'id=+/&';
  const singleURL = readURL('/entity', { namespace: '', kind, key });

  await deleteEntity(singleURL);
  await deleteSelectedEntities({ namespace: '', kind }, { keys: [key] });
  await deleteAllEntities({ namespace: '', kind });

  assert.deepEqual(fetch.mock.calls.map(call => call.arguments), [
    [singleURL, { method: 'DELETE' }],
    ['/api/entities/delete?namespace=&kind=Item+%26+Type', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ keys: [key] }),
    }],
    ['/api/entities/delete-all', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ namespace: '', kind }),
    }],
  ]);
});

test('deletion preserves the API error message after a partial failure', async context => {
  context.mock.method(globalThis, 'fetch', async () =>
    Response.json({ error: { message: 'A batch could not be deleted.' } }, { status: 503 }),
  );

  await assert.rejects(deleteAllEntities({ namespace: '', kind: 'Item' }), /A batch could not be deleted/);
});

test('matching deletion uses the same typed filters and ordering as the listing', async context => {
  const fetch = context.mock.method(globalThis, 'fetch', async () => new Response(null, { status: 204 }));
  const scope = { namespace: '', kind: 'Item', sort: 'rank', direction: 'desc' as const };
  const filters = [{ name: 'rank', type: 'Integer' as const, operator: '<=' as const, value: '9223372036854775807' }];
  const url = new URL(readURL('/entities', { ...scope, filters: JSON.stringify(filters) }), 'http://localhost');

  await deleteMatchingEntities({ ...scope, filters });

  const [path, request] = fetch.mock.calls[0].arguments;

  assert.equal(path, '/api/entities/delete-matching');
  assert.deepEqual(JSON.parse(String(request?.body)), { ...scope, filters: JSON.parse(url.searchParams.get('filters')!) });
});
