import assert from 'node:assert/strict';
import test from 'node:test';
import { patchEntity, readURL } from '../src/api/client.ts';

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
