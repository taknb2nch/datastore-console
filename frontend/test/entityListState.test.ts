import assert from 'node:assert/strict';
import test from 'node:test';
import { initialListState, listViewState, updateList } from '../src/components/entityListState.ts';

test('page changes clear selection and Previous restores the previous cursor', () => {
  const first = updateList(initialListState(), { type: 'select', key: 'first', checked: true });
  const second = updateList(first, { type: 'next', cursor: 'second-page' });
  const third = updateList(second, { type: 'next', cursor: 'third-page' });
  const selectedThird = updateList(third, { type: 'selectPage', keys: ['third', 'fourth'] });
  const back = updateList(selectedThird, { type: 'previous' });

  assert.deepEqual([...first.selected], ['first']);
  assert.deepEqual([...second.selected], []);
  assert.deepEqual([...back.selected], []);
  assert.deepEqual(back.cursors, [undefined, 'second-page']);
  assert.deepEqual(updateList(back, { type: 'previous' }).cursors, [undefined]);
});

test('sorting toggles direction, while refresh and page-size changes preserve the sort', () => {
  const withCursor = updateList(initialListState(), { type: 'next', cursor: 'cursor' });
  const selected = updateList(withCursor, { type: 'selectPage', keys: ['a', 'b'] });
  const ascending = updateList(selected, { type: 'sort', name: 'Rank' });
  const descending = updateList(ascending, { type: 'sort', name: 'Rank' });
  const refreshed = updateList(descending, { type: 'reset' });

  assert.deepEqual(ascending.cursors, [undefined]);
  assert.deepEqual([...ascending.selected], []);
  assert.deepEqual(ascending.sort, { name: 'Rank', direction: 'asc' });
  assert.deepEqual(descending.sort, { name: 'Rank', direction: 'desc' });
  assert.deepEqual(refreshed.sort, descending.sort);
  assert.equal(refreshed.request, descending.request + 1);
});

test('reset requests a fresh result when the list is already on its first page', () => {
  const first = initialListState();
  const refreshed = updateList(first, { type: 'reset' });

  assert.deepEqual(refreshed.cursors, first.cursors);
  assert.equal(refreshed.request, first.request + 1);
});

test('lock navigation during reads and keep the mounted list during Refresh all', () => {
  const ready = {
    statusLoading: false,
    namespacesLoading: false,
    namespaceAvailable: true,
    kindsLoading: false,
    listLoading: false,
    kind: 'Member',
  };

  const initial = { ...ready, namespaceAvailable: false, namespacesLoading: true, kind: '' };
  const locked = { busy: true, checking: true, showEntities: true };

  assert.deepEqual(listViewState(initial), { ...locked, showEntities: false });
  assert.deepEqual(listViewState({ ...initial, kind: ready.kind }), locked);
  assert.deepEqual(listViewState({ ...ready, kindsLoading: true }), locked);
  assert.deepEqual(listViewState({ ...ready, statusLoading: true }), locked);
  assert.deepEqual(listViewState({ ...ready, listLoading: true }), { ...locked, checking: false });
  assert.deepEqual(listViewState(ready), { busy: false, checking: false, showEntities: true });

  const failed = { ...ready, namespaceAvailable: false, kindsLoading: true };

  assert.deepEqual(listViewState(failed), { busy: false, checking: false, showEntities: false });
});
