import assert from 'node:assert/strict';
import test from 'node:test';
import { readURL } from '../src/api/client.ts';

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
