import { useState } from 'react';
import { readURL } from './api/client';
import { useRead } from './api/useRead';
import { EntityList } from './components/EntityList';
import type { PageSize } from './components/entityListState';

export function App() {
  const [panelOpen, setPanelOpen] = useState(true);
  const [revision, setRevision] = useState(0);
  const [namespaceRevision, setNamespaceRevision] = useState(0);
  const [limit, setLimit] = useState<PageSize>(50);
  const [namespace, setNamespace] = useState('');
  const [kind, setKind] = useState('');
  const [deleteError, setDeleteError] = useState<string>();
  const status = useRead<'/status'>(readURL('/status'), revision);
  const namespaces = useRead<'/namespaces'>(readURL('/namespaces'), revision);
  const namespaceAvailable = namespaces.state === 'success' && namespaces.data.namespaces.includes(namespace);
  const kinds = useRead<'/kinds'>(namespaceAvailable ? readURL('/kinds', { namespace }) : null, revision + namespaceRevision);
  const showEntities = kind !== '' && namespaceAvailable;

  if (namespaces.state === 'success' && !namespaceAvailable && namespace !== '') {
    setNamespace('');
    setNamespaceRevision(current => current + 1);
    setKind('');
  }

  if (kind !== '' && kinds.state === 'success' && !kinds.data.kinds.includes(kind)) {
    setKind('');
  }

  const connected = status.state === 'success' && status.data.connected;
  const statusLabel = status.state === 'loading' ? 'Checking connection…' : connected ? 'Connected' : 'Disconnected';
  const statusMessage = status.state === 'error' ? status.message
    : status.state === 'success' && !connected ? status.data.message : undefined;

  function refreshAfterDelete(error?: string) {
    setDeleteError(error);
    setNamespaceRevision(current => current + 1);
  }

  return (
    <>
      <header className="app-header">
        <h1>Datastore Console</h1>
        <div className="controls">
          <span className="connection" data-connected={connected} role="status">{statusLabel}</span>
          <button type="button" onClick={() => {
            setDeleteError(undefined);
            setRevision(current => current + 1);
          }}>Refresh all</button>
        </div>
      </header>
      {statusMessage && <p className="connection-error error" role="alert">{statusMessage}</p>}
      {deleteError && <p className="connection-error error" role="alert">{deleteError}</p>}
      <main className={panelOpen ? undefined : 'collapsed'}>
        <aside aria-label="Namespace and Kinds">
          <button type="button" className="panel-toggle" aria-controls="navigation" aria-expanded={panelOpen}
            aria-label={panelOpen ? 'Hide sidebar' : 'Show sidebar'} onClick={() => setPanelOpen(open => !open)}>
            <svg width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.5" aria-hidden="true">
              <rect x="1.5" y="3" width="17" height="14" rx="2" />
              <path d="M7 3v14" />
              <path d={panelOpen ? 'M14 7l-3 3 3 3' : 'M11 7l3 3-3 3'} />
            </svg>
          </button>
          <div id="navigation" hidden={!panelOpen}>
            <div className="namespace">
              <label htmlFor="namespace">Namespace</label>
              <select id="namespace" value={namespace} disabled={namespaces.state !== 'success'} onChange={event => {
                setDeleteError(undefined);
                setNamespace(event.target.value);
                setNamespaceRevision(current => current + 1);
                setKind('');
              }}>
                {(namespaces.state === 'success' ? namespaces.data.namespaces : [namespace]).map(name => (
                  <option key={name} value={name}>{name || '(default)'}</option>
                ))}
              </select>
            </div>
            {namespaces.state === 'loading' && <p role="status">Loading namespaces…</p>}
            {namespaces.state === 'error' && <p className="error" role="alert">{namespaces.message}</p>}
            <h2>Kinds</h2>
            {namespaceAvailable && kinds.state === 'loading' && <p role="status">Loading kinds…</p>}
            {kinds.state === 'error' && <p className="error" role="alert">{kinds.message}</p>}
            {kinds.state === 'success' && (kinds.data.kinds.length === 0 ? <p>No kinds found.</p> : (
              <ul className="kind-list">
                {kinds.data.kinds.map(name => (
                  <li key={name}>
                    <button type="button" aria-pressed={name === kind} onClick={() => {
                      setDeleteError(undefined);
                      setKind(name);
                    }}>{name}</button>
                  </li>
                ))}
              </ul>
            ))}
          </div>
        </aside>
        {kind && (
          <div hidden={!showEntities}>
            <EntityList key={JSON.stringify([namespace, kind])} namespace={namespace} kind={kind}
              limit={limit} onLimitChange={setLimit} revision={revision} ready={showEntities} checkingKind={kinds.state === 'loading'}
              onDeleted={refreshAfterDelete} />
          </div>
        )}
        {!showEntities && (
          <p className="empty-panel">
            {kind && namespaces.state === 'loading' ? 'Refreshing list…'
              : kind ? 'Entity list unavailable.' : 'Select a kind to view its entities.'}
          </p>
        )}
      </main>
    </>
  );
}
