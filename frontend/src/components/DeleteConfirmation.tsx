import { useEffect, useId, useRef, useState } from 'react';

export type Deletion =
  | { type: 'single'; key: string; label: string }
  | { type: 'selected'; keys: string[] }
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
  const action = deletion.type === 'all' ? 'Delete All' : deletion.type === 'selected' ? 'Delete Selected' : 'Delete';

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
    <dialog ref={dialog} className="delete-confirmation" aria-labelledby={title} aria-describedby={description}
      onCancel={event => {
        event.preventDefault();
        cancel();
      }}>
      <h2 id={title}>{action}</h2>
      <p id={description}>
        {deletion.type === 'all' ? <>Delete all entities in Kind <strong>{kind}</strong> and Namespace <strong>{namespace || '(default)'}</strong>?</>
          : deletion.type === 'selected' ? <>Delete {deletion.keys.length} selected {deletion.keys.length === 1 ? 'entity' : 'entities'}?</>
          : <>Delete entity <strong>{deletion.label}</strong>?</>}
      </p>
      <div className="controls">
        <button type="button" disabled={pending} autoFocus onClick={cancel}>Cancel</button>
        <button type="button" className="danger" disabled={pending} onClick={confirm}>{action}</button>
        {pending && <span role="status">Deleting…</span>}
      </div>
    </dialog>
  );
}
