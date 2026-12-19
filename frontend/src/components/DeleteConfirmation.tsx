import type { Filter } from './EntityFilters';
import { useEffect, useId, useRef, useState } from 'react';

export type Deletion =
  | { type: 'single'; key: string; label: string }
  | { type: 'selected'; keys: string[] }
  | { type: 'matching'; filters: Filter[]; sort: { name: string; direction: 'asc' | 'desc' } }
  | { type: 'all' };

export function DeleteConfirmation({ deletion, namespace, kind, onConfirm, onCancel }: {
  deletion: Deletion;
  namespace: string;
  kind: string;
  onConfirm: () => Promise<void>;
  onCancel: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const running = useRef(false);
  const [pending, setPending] = useState(false);
  const title = useId();
  const description = useId();
  const target = useId();
  const action = deletion.type === 'matching' ? 'Delete Matching'
    : deletion.type === 'all' ? 'Delete All' : deletion.type === 'selected' ? 'Delete Selected' : 'Delete';

  useEffect(() => {
    const element = dialog.current!;
    element.showModal();

    return () => element.close();
  }, []);

  function cancel() {
    if (!running.current) {
      onCancel();
    }
  }

  async function confirm() {
    if (running.current) {
      return;
    }

    running.current = true;
    setPending(true);
    await onConfirm();
  }

  return (
    <dialog ref={dialog} className="modal delete-confirmation" aria-labelledby={title} aria-describedby={`${description} ${target}`}
      onCancel={event => {
        event.preventDefault();
        cancel();
      }}>
      <header>
        <h2 id={title}>{action}</h2>
        <p id={description}>This action cannot be undone.</p>
      </header>
      <dl id={target} className="delete-target">
        <dt>Namespace</dt>
        <dd>{namespace || '(default)'}</dd>
        <dt>Kind</dt>
        <dd>{kind}</dd>
        {deletion.type === 'matching' ? (
          <>
            <dt>Filters</dt>
            <dd>{deletion.filters.map((filter, index) => (
              <div key={index}>{filter.name} ({filter.type}) {filter.operator} {JSON.stringify(filter.value)}</div>
            ))}</dd>
            <dt>Sort</dt>
            <dd>{deletion.sort.name} ({deletion.sort.direction})</dd>
            <dt>Entities</dt>
            <dd>All matching entities across all pages, including those outside the current page.</dd>
          </>
        ) : deletion.type === 'single' ? (
          <>
            <dt>Key</dt>
            <dd className="key-cell">{deletion.label}</dd>
          </>
        ) : (
          <>
            <dt>Entities</dt>
            <dd>{deletion.type === 'all' ? 'All entities' : `${deletion.keys.length} selected`}</dd>
          </>
        )}
      </dl>
      <footer className="controls">
        {pending && <span role="status">Deleting…</span>}
        <button type="button" disabled={pending} autoFocus onClick={cancel}>Cancel</button>
        <button type="button" className="danger" disabled={pending} onClick={confirm}>{action}</button>
      </footer>
    </dialog>
  );
}
