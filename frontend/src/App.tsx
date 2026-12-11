import { useState } from 'react';
import { readURL } from './api/client';
import { useRead } from './api/useRead';
import { EntityList } from './components/EntityList';
import type { PageSize } from './components/entityListState';

export function App() {
  const [revision, setRevision] = useState(0);
  const [namespaceRevision, setNamespaceRevision] = useState(0);
  const [limit, setLimit] = useState<PageSize>(50);
  const [namespace, setNamespace] = useState('');
  const [kind, setKind] = useState('');
  const status = useRead<'/status'>(readURL('/status'), revision);
  const namespaces = useRead<'/namespaces'>(readURL('/namespaces'), revision);
  const namespaceAvailable = namespaces.state === 'success' && namespaces.data.namespaces.includes(namespace);
  const kinds = useRead<'/kinds'>(namespaceAvailable ? readURL('/kinds', { namespace }) : null, revision + namespaceRevision);
  const kindAvailable = kinds.state === 'success' && kinds.data.kinds.includes(kind);

  if (namespaces.state === 'success' && !namespaceAvailable && namespace !== '') {
    setNamespace('');
    setNamespaceRevision(current => current + 1);
    setKind('');
  }

  if (kinds.state === 'success' && !kindAvailable && kind !== '') {
    setKind('');
  }

  const connected = status.state === 'success' && status.data.connected;
  const statusLabel = status.state === 'loading' ? 'Checking connection…' : connected ? 'Connected' : 'Disconnected';
  const statusMessage = status.state === 'error' ? status.message
    : status.state === 'success' && !connected ? status.data.message : undefined;

  return (
    <>
      <header className="app-header">
        <h1>Datastore Console</h1>
        <div className="controls">
          <span className="connection" data-connected={connected} role="status">{statusLabel}</span>
          <button type="button" onClick={() => setRevision(current => current + 1)}>Refresh all</button>
        </div>
      </header>
      {statusMessage && <p className="connection-error error" role="alert">{statusMessage}</p>}
      <main>
        <aside aria-label="Namespace and Kinds">
          <div className="namespace">
            <label htmlFor="namespace">Namespace</label>
            <select id="namespace" value={namespace} disabled={namespaces.state !== 'success'} onChange={event => {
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
                  <button type="button" aria-pressed={name === kind} onClick={() => setKind(name)}>{name}</button>
                </li>
              ))}
            </ul>
          ))}
        </aside>
        {kind && (
          <div hidden={!kindAvailable}>
            <EntityList key={JSON.stringify([namespace, kind])} namespace={namespace} kind={kind}
              limit={limit} onLimitChange={setLimit} revision={revision} ready={kindAvailable} />
          </div>
        )}
        {!kindAvailable && (
          <p className="empty-panel">
            {kind && (namespaces.state === 'loading' || (namespaceAvailable && kinds.state === 'loading')) ? 'Refreshing list…'
              : kind ? 'Entity list unavailable.' : 'Select a kind to view its entities.'}
          </p>
        )}
      </main>
    </>
  );
}
