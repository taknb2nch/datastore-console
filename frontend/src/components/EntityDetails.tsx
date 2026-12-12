import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { patchEntity, readURL } from '../api/client';
import type { components } from '../api/openapi.gen';
import { useRead } from '../api/useRead';
import { keyLabel, valueLabel } from './entityLabels';
import { formattedJSON, isContainer, saveState } from './propertyValidation';

type Property = components['schemas']['Property'];
type Draft = string | boolean;

export function EntityDetails({ namespace, kind, entityKey, onClose, onSaved, onDelete }: {
  namespace: string;
  kind: string;
  entityKey: string;
  onClose: () => void;
  onSaved: () => void;
  onDelete?: (label: string) => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const title = useId();
  const saving = useRef(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string>();
  const [drafts, setDrafts] = useState(new Map<string, Draft>());
  const url = readURL('/entity', { namespace, kind, key: entityKey });
  const result = useRead<'/entity'>(url, 0);

  useEffect(() => {
    const element = dialog.current!;
    element.showModal();

    return () => element.close();
  }, []);

  const properties = result.state === 'success' ? result.data.properties : [];
  const { changes, errors, canSave } = saveState(properties, drafts, result.state === 'success', pending);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();

    if (saving.current || !canSave) {
      return;
    }

    if (changes.length === 0) {
      onClose();

      return;
    }

    saving.current = true;
    setPending(true);
    setError(undefined);

    try {
      await patchEntity(url, { changes });
      onSaved();
    } catch (error) {
      setError(error instanceof Error ? error.message : 'Could not save the entity.');
    } finally {
      saving.current = false;
      setPending(false);
    }
  }

  function propertyValue(property: Property) {
    const value = drafts.get(property.name) ?? property.value;

    function edit(input: Draft) {
      setDrafts(current => new Map(current).set(property.name, input));
    }

    if (isContainer(property)) {
      const json = typeof value === 'string' ? value : formattedJSON(property);

      return (
        <>
          <textarea readOnly={!property.editable} className="json-value" aria-label={property.name} aria-invalid={errors.has(property.name)}
            spellCheck={false} rows={Math.min(12, json.split('\n').length + 1)}
            value={json} onChange={event => edit(event.target.value)} />
          {(property.type === 'EmbeddedEntity' || (property.value as Property[]).some(item => item.type === 'EmbeddedEntity')) && (
            <details>
              <summary>Original properties and indexes</summary>
              <pre>{JSON.stringify(property.value, null, 2)}</pre>
            </details>
          )}
        </>
      );
    }

    if (property.editable && property.type === 'Boolean' && typeof value === 'boolean') {
      return (
        <select aria-label={property.name} aria-invalid={errors.has(property.name)} value={String(value)} onChange={event => edit(event.target.value === 'true')}>
          <option value="true">true</option>
          <option value="false">false</option>
        </select>
      );
    }

    if (property.editable && typeof value === 'string') {
      if (property.type === 'String') {
        return <textarea aria-label={property.name} aria-invalid={errors.has(property.name)} value={value} rows={2} onChange={event => edit(event.target.value)} />;
      }

      return <input aria-label={property.name} aria-invalid={errors.has(property.name)} value={value} onChange={event => edit(event.target.value)} />;
    }

    return <pre>{valueLabel(value)}</pre>;
  }

  return (
    <dialog ref={dialog} className="modal entity-details" aria-labelledby={title}
      onCancel={event => {
        event.preventDefault();

        if (!saving.current) {
          onClose();
        }
      }}>
      <form onSubmit={save}>
        <header>
          <button type="button" className="close" aria-label="Close" disabled={pending} onClick={onClose}>×</button>
          <h2 id={title}>Entity details</h2>
          {result.state === 'success' && <p className="key-cell">{keyLabel(result.data.keyPath)}</p>}
        </header>
        {result.state === 'loading' && <p role="status">Loading entity…</p>}
        {result.state === 'error' && <p className="error" role="alert">{result.message}</p>}
        {result.state === 'success' && properties.length === 0 && <p>No properties.</p>}
        {properties.length > 0 && (
          <div className="table-wrap">
            <fieldset disabled={pending} aria-label="Properties">
              <table>
                <thead>
                  <tr><th scope="col">Property</th><th scope="col">Type</th><th scope="col">Indexed</th><th scope="col">Value</th></tr>
                </thead>
                <tbody>
                  {[...properties].sort((a, b) => a.name.localeCompare(b.name)).map(property => (
                    <tr key={property.name}>
                      <th scope="row"><span>{property.name}</span></th>
                      <td>{property.type}</td>
                      <td>{property.indexed ? 'Yes' : 'No'}</td>
                      <td>
                        {propertyValue(property)}
                        {errors.has(property.name) && <p className="error" role="status">{errors.get(property.name)}</p>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </fieldset>
          </div>
        )}
        {error && <p className="error" role="alert">{error}</p>}
        <footer className="controls">
          <button type="button" disabled={pending} onClick={onClose}>Cancel</button>
          {onDelete && result.state === 'success' && (
            <button type="button" className="danger" disabled={pending}
              onClick={() => onDelete(keyLabel(result.data.keyPath))}>Delete</button>
          )}
          <button type="submit" disabled={!canSave}>Save</button>
          {pending && <span role="status">Saving…</span>}
        </footer>
      </form>
    </dialog>
  );
}
