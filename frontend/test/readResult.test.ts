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
