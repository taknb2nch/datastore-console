import assert from 'node:assert/strict';
import test from 'node:test';
import { formattedJSON, inputError, saveState } from '../src/components/propertyValidation.ts';

test('validate edits without rounding numbers or normalizing dates', () => {
  for (const [type, valid, invalid] of [
    ['Integer', '9223372036854775807', '9223372036854775808'],
    ['Double', '-.1e2', '1e309'],
    ['Timestamp', '2024-02-29T00:00:00.123456000Z', '2025-02-29T00:00:00Z'],
    ['Timestamp', '2026-01-01T10:10:10+09:00', '2026-01-01T10:10:10.0000001Z'],
    ['String', 'あ'.repeat(500), 'あ'.repeat(501)],
  ] as const) {
    assert.equal(inputError({ type, indexed: true }, valid), undefined);
    assert.ok(inputError({ type, indexed: true }, invalid));
  }
});

test('match the API string, number and timestamp limits', () => {
  const text = { type: 'String', indexed: false } as const;

  assert.equal(inputError(text, 'a'.repeat(1_000_000)), undefined);
  assert.ok(inputError(text, 'a'.repeat(1_000_001)));
  assert.equal(inputError({ type: 'Integer', indexed: true }, '+1'), undefined);

  for (const [type, value] of [
    ['Integer', ''], ['Integer', ' 1'], ['Integer', '-9223372036854775809'],
    ['Double', 'Infinity'], ['Double', 'NaN'],
    ['Timestamp', '2025-13-01T00:00:00Z'], ['Timestamp', '2025-01-01t00:00:00z'],
    ['Timestamp', '0001-01-01T00:30:00+01:00'], ['Timestamp', '9999-12-31T23:30:00-01:00'],
  ] as const) {
    assert.ok(inputError({ type, indexed: false }, value));
  }
});

test('Save closes unchanged drafts and only submits valid edits after loading', () => {
  const properties = [{ name: 'Count', type: 'Integer' as const, indexed: true, editable: true, value: '1' }];
  const drafts = new Map<string, string>();
  const state = () => saveState(properties, drafts, true, false);

  assert.equal(saveState([], drafts, false, false).canSave, false);
  assert.equal(state().canSave, true);
  assert.deepEqual(state().changes, []);

  drafts.set('Count', '-');
  assert.equal(state().canSave, false);
  assert.ok(state().errors.has('Count'));

  drafts.set('Count', '2');
  assert.equal(state().canSave, true);
  assert.deepEqual(state().changes, [{ name: 'Count', value: '2' }]);
  assert.equal(saveState(properties, drafts, true, true).canSave, false);

  drafts.set('Count', '1');
  assert.equal(state().canSave, true);
  assert.deepEqual(state().changes, []);
});

test('validate nested JSON and ignore whitespace', () => {
  const property = {
    name: 'items', type: 'Array' as const, indexed: true, editable: true,
    value: [{ type: 'EmbeddedEntity', value: { properties: [
      { name: 'id', type: 'Integer', value: '9223372036854775807', indexed: false },
    ] } }, { type: 'Null', value: null }],
  };

  const state = (value: string) => saveState([property], new Map([['items', value]]), true, false);
  const json = '[{"id":9223372036854775807}, null]';

  assert.deepEqual(state(json).changes, []);
  assert.equal(state(json.replace('5807', '5806')).changes.length, 1);

  for (const bad of ['[', '[]', json.replace('id', 'name'), json.replace('9223372036854775807', '"1"'), json.replace('id', 'id":0,"id'),
    json.replace('5807', '5808'), json.replace('null', 'false'), json.replace('null', '1e400')]) {
    assert.equal(state(bad).canSave, false, bad);
  }
});

test('natural JSON preserves numeric tokens and reconstructs typed API values', () => {
  const property = {
    name: 'items', type: 'Array' as const, indexed: true, editable: true,
    value: [
      { type: 'Integer', value: '-9223372036854775808' },
      { type: 'Double', value: '5' },
      { type: 'String', value: '5' },
      { type: 'Boolean', value: true },
      { type: 'Timestamp', value: '2026-01-01T00:00:00.123456Z' },
      { type: 'Key', value: { name: 'a:b' } },
      { type: 'Double', value: 'NaN' },
    ],
  };

  const state = (value: string) => saveState([property], new Map([['items', value]]), true, false);
  const json = formattedJSON(property);
  assert.ok(json.startsWith('[\n  -9223372036854775808,\n  5,\n  "5",\n  true,'));
  assert.deepEqual(state(json.replace('  5,', '  5.0,')).changes, []);

  const edited = json.replace('5808', '5807').replace('  5,', '  6,').replace('true', 'false');
  const expected = property.value.map(item => [item.type, item.value]);
  expected[0][1] = '-9223372036854775807';
  expected[1][1] = '6';
  expected[3][1] = false;
  assert.deepEqual(state(edited).changes, [{ name: 'items', value: JSON.stringify(expected) }]);

  for (const bad of ['"5"', '1e400', '1e-400', '9007199254740993', '5.0000000000000001']) {
    assert.equal(state(json.replace('  5,', '  ' + bad + ',')).canSave, false);
  }

  for (const bad of [json.replace('5808', '5809'), json.replace('a:b', 'x'), json.replace('NaN', '0'),
    json.replace('123456', '1234567'), json.replace('"5"', '5'), json.replace('true', '1')]) {
    assert.equal(state(bad).canSave, false);
  }
});

test('embedded JSON matches names regardless of order and preserves read-only values', () => {
  const property = {
    name: 'data', type: 'EmbeddedEntity' as const, indexed: true, editable: true,
    value: { properties: [
      { name: '__proto__', type: 'Integer', value: '123', editable: false },
      { name: 'a.b', type: 'GeoPoint', value: { latitude: 35.6, longitude: 1 }, editable: false },
      { name: '', type: 'String', value: 'a":b😀' },
      { name: 'empty', type: 'Array', value: [] },
      { name: 'object', type: 'EmbeddedEntity', value: { properties: [] } },
    ] },
  };

  const state = (value: string) => saveState([property], new Map([['data', value]]), true, false);
  const json = formattedJSON(property);
  const reordered = JSON.stringify(Object.fromEntries(Object.entries(JSON.parse(json)).reverse()));
  const unchanged = state(reordered.replace('35.6', '35.60'));
  assert.equal(unchanged.canSave, true);
  assert.deepEqual(unchanged.changes, []);
  assert.equal(state(json.replace('123', '124')).canSave, false);
  assert.match(state(json.replace('35.6', '35.7')).errors.get('data')!, /\["a\.b"\]/);
  assert.equal(state(json.replace('😀', 'edited')).changes.length, 1);
});
