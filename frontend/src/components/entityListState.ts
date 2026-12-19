export type PageSize = 25 | 50 | 100 | 200;
type Direction = 'asc' | 'desc';

export function initialListState() {
  return {
    sort: { name: '__key__', direction: 'asc' as Direction },
    cursors: [undefined] as (string | undefined)[],
    selected: new Set<string>(),
    request: 0,
  };
}

type ListState = ReturnType<typeof initialListState>;
export type ListAction =
  | { type: 'reset' }
  | { type: 'sort'; name: string }
  | { type: 'next'; cursor: string }
  | { type: 'previous' }
  | { type: 'select'; key: string; checked: boolean }
  | { type: 'selectPage'; keys: string[] };

export function updateList(state: ListState, action: ListAction): ListState {
  switch (action.type) {
    case 'select': {
      const selected = new Set(state.selected);

      if (action.checked) {
        selected.add(action.key);
      } else {
        selected.delete(action.key);
      }

      return { ...state, selected };
    }
    case 'selectPage':
      return { ...state, selected: new Set(action.keys) };
    case 'previous':
      if (state.cursors.length === 1) {
        return state;
      }

      return resetPage(state, state.cursors.slice(0, -1));
    case 'next':
      return resetPage(state, [...state.cursors, action.cursor]);
    case 'sort': {
      const direction = state.sort.name === action.name && state.sort.direction === 'asc' ? 'desc' : 'asc';

      return resetPage({ ...state, sort: { name: action.name, direction } });
    }
    case 'reset':
      return resetPage(state);
  }
}

function resetPage(state: ListState, cursors: (string | undefined)[] = [undefined]): ListState {
  return { ...state, cursors, selected: new Set(), request: state.request + 1 };
}

export function listViewState({ statusLoading, namespacesLoading, namespaceAvailable, kindsLoading, listLoading, kind }: {
  statusLoading: boolean;
  namespacesLoading: boolean;
  namespaceAvailable: boolean;
  kindsLoading: boolean;
  listLoading: boolean;
  kind: string;
}) {
  const checking = statusLoading || namespacesLoading || (namespaceAvailable && kindsLoading);

  return {
    checking,
    busy: checking || listLoading,
    showEntities: kind !== '' && (namespaceAvailable || namespacesLoading),
  };
}
