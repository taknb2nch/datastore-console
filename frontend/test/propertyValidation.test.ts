import assert from 'node:assert/strict';
import test from 'node:test';
import { inputError, saveState } from '../src/components/propertyValidation.ts';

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

test('validate nested typed JSON and ignore whitespace', () => {
  const property = {
    name: 'items', type: 'Array' as const, indexed: true, editable: true,
    value: [{ type: 'EmbeddedEntity', value: { properties: [
      { name: 'id', type: 'Integer', value: '9223372036854775807', indexed: false },
    ] } }, { type: 'Null', value: null }],
  };

  const state = (value: string) => saveState([property], new Map([['items', value]]), true, false);
  const json = '[["EmbeddedEntity", [["id","Integer","9223372036854775807"]]], ["Null", null]]';

  assert.deepEqual(state(json).changes, []);
  assert.equal(state(json.replace('5807', '5806')).changes.length, 1);

  for (const bad of ['[', '[]', json.replace('id', 'name'), json.replace('Integer', 'String'),
    json.replace('5807', '5808'), json.replace('null', 'false')]) {
    assert.equal(state(bad).canSave, false, bad);
  }
});
