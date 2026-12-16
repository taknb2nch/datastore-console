import { Loading } from './Loading';
import { useLayoutEffect, useReducer, useRef, useState } from 'react';
import { deleteAllEntities, deleteEntity, deleteSelectedEntities, readURL } from '../api/client';
import { useRead } from '../api/useRead';
import { DeleteConfirmation, type Deletion } from './DeleteConfirmation';
import { EntityDetails } from './EntityDetails';
import { keyLabel, valueLabel } from './entityLabels';
import { pageDirection } from './pageDirection';
import { initialListState, updateList, type PageSize } from './entityListState';

export function EntityList({ namespace, kind, limit, onLimitChange, revision, ready, checking, onLoadingChange, onDeleted }: {
  namespace: string;
  kind: string;
  limit: PageSize;
  onLimitChange: (limit: PageSize) => void;
  revision: number;
  ready: boolean;
  checking: boolean;
  onLoadingChange: (loading: boolean) => void;
  onDeleted: (error?: string) => void;
}) {
  const [{ sort, cursors, selected, request }, dispatch] = useReducer(updateList, undefined, initialListState);
  const [lastRevision, setLastRevision] = useState(revision);
  const [detailKey, setDetailKey] = useState<string>();
  const [deletion, setDeletion] = useState<Deletion>();
  const tableWrap = useRef<HTMLDivElement>(null);
  const previous = useRef<HTMLButtonElement>(null);
  const next = useRef<HTMLButtonElement>(null);
  const canDelete = !(kind.startsWith('__') && kind.endsWith('__'));

  if (lastRevision !== revision) {
    setLastRevision(revision);
    dispatch({ type: 'reset' });
  }

  const page = useRead<'/entities'>(ready ? readURL('/entities', {
    namespace, kind, limit, cursor: cursors.at(-1), sort: sort.name, direction: sort.direction,
  }) : null, request);
  const loading = ready && page.state === 'loading';
  const busy = checking || loading;

  useLayoutEffect(() => {
    onLoadingChange(loading);

    return () => onLoadingChange(false);
  }, [loading, onLoadingChange]);

  useLayoutEffect(() => {
    if (detailKey !== undefined || deletion) {
      return;
    }

    function handleKeyDown(event: KeyboardEvent) {
      const direction = pageDirection(event);

      if (!direction || (event.target instanceof HTMLElement &&
          (event.target.isContentEditable || event.target.matches('input, textarea, select')))) {
        return;
      }

      const button = direction === 'previous' ? previous.current : next.current;
      const table = tableWrap.current;

      if (!button || button.disabled || !table || table.scrollWidth > table.clientWidth) {
        return;
      }

      event.preventDefault();
      button.click();
    }

    window.addEventListener('keydown', handleKeyDown);

    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [detailKey, deletion]);

  const data = page.state === 'loading' ? page.previous : page.state === 'success' ? page.data : undefined;
  const entities = data?.entities ?? [];
  const nextCursor = page.state === 'success' && page.data.hasNext ? page.data.nextCursor : null;
  const columns = data
    ? [...new Set(entities.flatMap(entity => entity.properties.map(property => property.name)))].sort()
    : sort.name === '__key__' ? [] : [sort.name];
  const allSelected = entities.length > 0 && entities.every(entity => selected.has(entity.key));

  async function confirmDelete(target: Deletion) {
    let errorMessage: string | undefined;

    try {
      switch (target.type) {
        case 'single':
          await deleteEntity(readURL('/entity', { namespace, kind, key: target.key }));
          break;
        case 'selected':
          await deleteSelectedEntities({ namespace, kind }, { keys: target.keys });
          break;
        case 'all':
          await deleteAllEntities({ namespace, kind });
          break;
      }
    } catch (error) {
      errorMessage = error instanceof Error ? error.message : 'Could not delete entities.';
    }

    setDeletion(undefined);
    setDetailKey(undefined);
    dispatch({ type: 'reset' });
    onDeleted(errorMessage);
  }

  function header(name: string, label: string) {
    const active = sort.name === name;

    return (
      <th scope="col" key={name} aria-sort={active ? (sort.direction === 'asc' ? 'ascending' : 'descending') : undefined}>
        <button className="sort" type="button" onClick={() => dispatch({ type: 'sort', name })}>
          <span title={label}>{label}</span>{active && <span aria-hidden="true">{sort.direction === 'asc' ? ' ↑' : ' ↓'}</span>}
        </button>
      </th>
    );
  }

  return (
    <section className="entities" aria-label="Entity list" aria-busy={busy}>
      <div className="toolbar">
        <div>
          <h2>{kind}</h2>
          {selected.size > 0 && <span className="muted" role="status">{selected.size} selected</span>}
        </div>
        <div className="controls">
          <label htmlFor="page-size">Rows per page</label>
          <select id="page-size" disabled={busy} value={limit} onChange={event => {
            onLimitChange(Number(event.target.value) as PageSize);
            dispatch({ type: 'reset' });
          }}>
            <option value={25}>25</option>
            <option value={50}>50</option>
            <option value={100}>100</option>
          </select>
          <button type="button" disabled={busy} onClick={() => dispatch({ type: 'reset' })}>Refresh entities</button>
          <button type="button" className="danger" disabled={busy || !canDelete || selected.size === 0}
            onClick={() => setDeletion({ type: 'selected', keys: [...selected] })}>Delete Selected</button>
          <button type="button" className="danger" disabled={busy || !canDelete}
            onClick={() => setDeletion({ type: 'all' })}>Delete All</button>
        </div>
      </div>

      <div className="table-area">
        <div ref={tableWrap} className="table-wrap" inert={busy}>
          <table>
            <thead>
              <tr>
                <th scope="col" className="selection">
                  <input type="checkbox" aria-label="Select all entities on this page"
                    disabled={entities.length === 0} checked={allSelected}
                    ref={element => {
                      if (element) {
                        element.indeterminate = selected.size > 0 && !allSelected;
                      }
                    }}
                    onChange={event => dispatch({
                      type: 'selectPage', keys: event.target.checked ? entities.map(entity => entity.key) : [],
                    })} />
                </th>
                {header('__key__', 'Key')}
                {columns.map(name => header(name, name))}
              </tr>
            </thead>
            <tbody>
              {entities.map(entity => {
                const key = keyLabel(entity.keyPath);
                const properties = new Map(entity.properties.map(property => [property.name, property.value]));

                return (
                  <tr key={entity.key} data-selected={selected.has(entity.key)} onClick={() => setDetailKey(entity.key)}>
                    <td className="selection" onClick={event => event.stopPropagation()}>
                      <input type="checkbox" aria-label={`Select ${key}`} checked={selected.has(entity.key)}
                        onChange={event => dispatch({ type: 'select', key: entity.key, checked: event.target.checked })} />
                    </td>
                    <td className="key-cell"><button type="button" className="entity-key" title={key}>{key}</button></td>
                    {columns.map(name => <td key={name}>{valueLabel(properties.get(name))}</td>)}
                  </tr>
                );
              })}
            </tbody>
          </table>
          {page.state === 'error' && <p className="notice error" role="alert">{page.message}</p>}
          {page.state === 'success' && entities.length === 0 && (
            <p className="notice">{sort.name === '__key__' ? 'No entities found.' : 'No entities found for this sort.'}</p>
          )}
        </div>
        {busy && <Loading />}
      </div>

      <nav className="pagination" aria-label="Entity pages">
        <button ref={previous} type="button" disabled={busy || cursors.length === 1}
          onClick={() => dispatch({ type: 'previous' })}>Previous</button>
        <span aria-live="polite">Page {cursors.length}</span>
        <button ref={next} type="button" disabled={busy || nextCursor === null}
          onClick={() => { if (nextCursor !== null) dispatch({ type: 'next', cursor: nextCursor }); }}>Next</button>
      </nav>
      {detailKey !== undefined && (
        <EntityDetails namespace={namespace} kind={kind} entityKey={detailKey}
          onDelete={canDelete ? label => setDeletion({ type: 'single', key: detailKey, label }) : undefined}
          onClose={() => setDetailKey(undefined)}
          onSaved={() => {
            setDetailKey(undefined);
            dispatch({ type: 'reset' });
          }} />
      )}
      {deletion && (
        <DeleteConfirmation deletion={deletion} namespace={namespace} kind={kind}
          onCancel={() => setDeletion(undefined)} onConfirm={() => confirmDelete(deletion)} />
      )}
    </section>
  );
}
