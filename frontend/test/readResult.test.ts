import assert from 'node:assert/strict';
import test from 'node:test';
import { readResult } from '../src/api/readResult.ts';

test('keep previous rows only as a loading preview until success or error', () => {
  const result = { state: 'success' as const, data: ['row'] };
  const completed = { url: '/entities', revision: 1, result };
  const loading = { state: 'loading', previous: result.data };

  assert.equal(readResult(undefined, '/entities', 1).state, 'loading');
  assert.deepEqual(readResult(completed, '/entities', 2), loading);
  assert.deepEqual(readResult(completed, '/entities?cursor=next', 1), loading);
  assert.deepEqual(readResult(completed, null, 2), loading);
  assert.equal(readResult(completed, '/entities', 1), result);

  const error = { state: 'error' as const, message: 'Failed' };

  assert.equal(readResult({ ...completed, result: error }, '/entities', 1), error);
  assert.deepEqual(readResult({ ...completed, result: error }, '/entities', 2), { state: 'loading', previous: undefined });
});

test('repeating the same query ignores earlier successes and failures until the current request settles', () => {
  const url = '/entities?kind=Orders&limit=200';
  const previous = { state: 'success' as const, data: ['old'] };
  const latest = { state: 'success' as const, data: ['new'] };
  const failure = { state: 'error' as const, message: 'Late failure' };

  for (const result of [previous, failure]) {
    assert.equal(readResult({ url, revision: 2, result }, url, 3).state, 'loading');
  }

  assert.equal(readResult({ url, revision: 3, result: latest }, url, 3), latest);
});
