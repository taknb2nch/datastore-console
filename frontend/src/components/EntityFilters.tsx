import { useEffect, useState } from 'react';
import type { components } from '../api/openapi.gen';
import { inputError } from './propertyValidation';

export type Filter = components['schemas']['Filter'];
type Entity = components['schemas']['Entity'];
type Field = Pick<Filter, 'name' | 'type'>;
const blank: Filter = { name: '', type: 'String', operator: '=', value: '' };
const operators: Filter['operator'][] = ['=', '!=', '<', '<=', '>', '>='];

function fieldID({ name, type }: Field) {
  return JSON.stringify([name, type]);
}

export function EntityFilters({ open, busy, entities, onApply }: {
  open: boolean;
  busy: boolean;
  entities?: Entity[];
  onApply: (filters: Filter[]) => void;
}) {
  const [fields, setFields] = useState<Field[]>([]);
  const [rows, setRows] = useState([blank]);

  useEffect(() => {
    if (!entities) {
      return;
    }

    setFields(previous => {
      const choices = new Map(previous.map(field => [fieldID(field), field]));

      for (const entity of entities) {
        for (const { indexed, name, type } of entity.properties) {
          if (!indexed || !name || name.includes('.') || (name.startsWith('__') && name.endsWith('__'))) {
            continue;
          }

          if (type === 'String' || type === 'Boolean' || type === 'Integer' || type === 'Double' || type === 'Timestamp') {
            choices.set(fieldID({ name, type }), { name, type });
          }
        }
      }

      return [...choices.values()].sort((a, b) => a.name.localeCompare(b.name));
    });
  }, [entities]);

  if (!open) {
    return null;
  }

  const errors = rows.map(row => inputError({ type: row.type, indexed: true }, row.value));
  const invalid = !rows.length || rows.some((row, i) => !row.name || errors[i]);

  return (
    <div className="filters" inert={busy}>
      <div className="filter-rows">
        {rows.map((row, i) => {
          function change(update: Partial<Filter>) {
            setRows(rows.map((item, index) => index === i ? { ...item, ...update } : item));
          }

          return (
            <div className="filter-row" key={i}>
              <select aria-label="Property" value={row.name ? fieldID(row) : ''} onChange={event => {
                const field = fields[event.target.selectedIndex - 1];
                change({ ...field, value: field.type === 'Boolean' ? 'true' : '' });
              }}>
                <option disabled value="">Property</option>
                {fields.map(field => (
                  <option key={fieldID(field)} value={fieldID(field)}>{field.name} ({field.type})</option>
                ))}
              </select>
              <select aria-label="Operator" value={row.operator}
                onChange={event => change({ operator: operators[event.target.selectedIndex] })}>
                {operators.map(op => <option key={op}>{op}</option>)}
              </select>
              {row.type === 'Boolean' ? (
                <select aria-label="Value" value={row.value} onChange={event => change({ value: event.target.value })}>
                  <option>true</option>
                  <option>false</option>
                </select>
              ) : (
                <input aria-label="Value" disabled={!row.name} value={row.value} aria-invalid={!!errors[i]}
                  placeholder={row.type === 'Timestamp' ? '2026-01-01T00:00:00Z' : 'Value'}
                  inputMode={row.type === 'Integer' ? 'numeric' : row.type === 'Double' ? 'decimal' : 'text'}
                  onChange={event => change({ value: event.target.value })} />
              )}
              <button type="button" aria-label="Remove filter" onClick={() => setRows(rows.filter((_, index) => index !== i))}>
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true">
                  <path d="M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7" />
                </svg>
              </button>
              {errors[i] && <small className="error">{errors[i]}</small>}
            </div>
          );
        })}
      </div>
      <div className="controls">
        <button type="button" onClick={() => setRows([...rows, blank])}>
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
            <path d="M4 12h16M12 4v16" />
          </svg>
          Add filter
        </button>
        <button type="button" onClick={() => {
          setRows([blank]);
          onApply([]);
        }}>Clear</button>
        <button type="button" disabled={invalid} onClick={() => onApply(rows)}>Run query</button>
      </div>
    </div>
  );
}
