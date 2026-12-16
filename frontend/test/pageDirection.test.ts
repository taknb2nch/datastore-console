import assert from 'node:assert/strict';
import test from 'node:test';
import { pageDirection } from '../src/components/pageDirection.ts';

const flags = {
  defaultPrevented: false, isComposing: false, repeat: false,
  ctrlKey: false, altKey: false, shiftKey: false, metaKey: false,
};

test('only unmodified left and right arrows change pages', () => {
  assert.equal(pageDirection({ ...flags, key: 'ArrowLeft' }), 'previous');
  assert.equal(pageDirection({ ...flags, key: 'ArrowRight' }), 'next');

  for (const key of ['ArrowUp', 'ArrowDown', 'Home', 'End', 'PageUp', 'PageDown']) {
    assert.equal(pageDirection({ ...flags, key }), undefined);
  }

  for (const flag of Object.keys(flags)) {
    assert.equal(pageDirection({ ...flags, key: 'ArrowRight', [flag]: true }), undefined, flag);
  }
});
