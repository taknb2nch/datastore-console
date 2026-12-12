import assert from 'node:assert/strict';
import test from 'node:test';
import { inputError } from '../src/components/propertyValidation.ts';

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
