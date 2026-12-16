import { Loading } from './components/Loading';
import { useState } from 'react';
import { readURL } from './api/client';
import { useRead } from './api/useRead';
import { EntityList } from './components/EntityList';
import { listViewState, type PageSize } from './components/entityListState';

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
  const [listLoading, setListLoading] = useState(false);

  const { checking, busy, showEntities } = listViewState({
    statusLoading: status.state === 'loading',
    namespacesLoading: namespaces.state === 'loading',
    namespaceAvailable,
    kindsLoading: kinds.state === 'loading',
    listLoading,
    kind,
  });

  if (namespaces.state === 'success' && !namespaceAvailable && namespace !== '') {
    setNamespace('');
    setNamespaceRevision(current => current + 1);
    setKind('');
  }

  if (kind !== '' && kinds.state === 'success' && !kinds.data.kinds.includes(kind)) {
    setKind('');
  }

  const version = status.state === 'success' ? status.data.version
    : status.state === 'loading' ? status.previous?.version : undefined;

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
        <div className="app-title">
          <h1>Datastore Console</h1>
        </div>
        <div className="controls">
          <span className="connection" data-connected={connected} role="status">{statusLabel}</span>
          <button type="button" disabled={busy} onClick={() => {
            setDeleteError(undefined);
            setRevision(current => current + 1);
          }}>Refresh all</button>
        </div>
      </header>
      {statusMessage && <p className="connection-error error" role="alert">{statusMessage}</p>}
      {deleteError && <p className="connection-error error" role="alert">{deleteError}</p>}
      <main className={panelOpen ? undefined : 'collapsed'}>
        <aside aria-label="Namespace and Kinds">
          <div id="navigation" hidden={!panelOpen}>
            <div className="namespace">
              <label htmlFor="namespace">Namespace</label>
              <select id="namespace" value={namespace} disabled={busy || namespaces.state !== 'success'} onChange={event => {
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
                    <button type="button" disabled={busy} aria-pressed={name === kind} onClick={() => {
                      setDeleteError(undefined);
                      setKind(name);
                    }}>{name}</button>
                  </li>
                ))}
              </ul>
            ))}
          </div>
          <footer className="sidebar-footer">
            {panelOpen && (
              <>
                <a className="repository" href="https://github.com/taknb2nch/datastore-console"
                  target="_blank" rel="noopener noreferrer" title="GitHub repository" aria-label="GitHub repository">
                  <svg width="16" height="16" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
                    <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38
                      0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13
                      -.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66
                      .07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15
                      -.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82a7.65 7.65 0 0 1 4 0
                      c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15
                      0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2
                      0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8Z" />
                  </svg>
                </a>
                {version && <span className="version">{version}</span>}
              </>
            )}
            <button type="button" className="panel-toggle" aria-controls="navigation" aria-expanded={panelOpen}
              aria-label={panelOpen ? 'Hide sidebar' : 'Show sidebar'} onClick={() => setPanelOpen(open => !open)}>
              <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"
                strokeWidth="1.75" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d={panelOpen ? 'M10 4L6 8l4 4' : 'M6 4l4 4-4 4'} />
              </svg>
            </button>
          </footer>
        </aside>
        {kind && (
          <div hidden={!showEntities}>
            <EntityList key={JSON.stringify([namespace, kind])} namespace={namespace} kind={kind}
              limit={limit} onLimitChange={setLimit} revision={revision} ready={namespaceAvailable} checking={checking}
              onLoadingChange={setListLoading}
              onDeleted={refreshAfterDelete} />
          </div>
        )}
        {!showEntities && (checking ? <div className="empty-panel"><Loading /></div> : (
          <p className="empty-panel">{kind ? 'Entity list unavailable.' : 'Select a kind to view its entities.'}</p>
        ))}
      </main>
    </>
  );
}
