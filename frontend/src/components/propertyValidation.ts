import type { components } from '../api/openapi.gen';

type Property = components['schemas']['Property'];

const timestamp = /^(\d{4}-\d{2}-\d{2})T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d{1,6}0{0,3})?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$/;

export function inputError(property: Pick<Property, 'type' | 'indexed'>, value: string | boolean) {
  if (typeof value === 'boolean') {
    return;
  }

  switch (property.type) {
    case 'String': {
      const limit = property.indexed ? 1500 : 1_000_000;

      if (new TextEncoder().encode(value).length > limit) {
        return `Enter at most ${limit} UTF-8 bytes.`;
      }

      break;
    }
    case 'Integer': {
      if (!/^[+-]?\d+$/.test(value) || BigInt.asIntN(64, BigInt(value)) !== BigInt(value)) {
        return 'Enter a signed 64-bit integer.';
      }

      break;
    }
    case 'Double': {
      if (!/^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$/.test(value) || !Number.isFinite(Number(value))) {
        return 'Enter a finite decimal number.';
      }

      break;
    }
    case 'Timestamp': {
      const date = timestamp.exec(value)?.[1];
      const year = new Date(value).getUTCFullYear();

      // Date normalizes impossible days such as February 30.
      const day = new Date(date ?? '');

      if (!date || Number.isNaN(day.getTime()) || !(year >= 1 && year <= 9999) || !day.toISOString().startsWith(date)) {
        return 'Enter an RFC3339 timestamp with whole microseconds.';
      }
    }
  }
}

export function saveState(properties: Property[], drafts: ReadonlyMap<string, string | boolean>, loaded: boolean, pending: boolean) {
  const errors = new Map<string, string>();

  const changes = properties.flatMap(property => {
    const value = drafts.get(property.name);

    if (value === undefined || value === property.value) {
      return [];
    }

    let message;

    if (isContainer(property)) {
      try {
        const input = JSON.parse(String(value));

        if (canonicalJSON(input) === canonicalJSON(JSON.parse(formattedJSON(property)))) {
          return [];
        }

        message = structureError(property, input);
      } catch {
        message = 'Enter valid JSON.';
      }
    } else {
      message = inputError(property, value);
    }

    if (message) {
      errors.set(property.name, message);
    }

    return [{ name: property.name, value }];
  });

  const canSave = loaded && !pending && errors.size === 0;

  return { changes, errors, canSave };
}

type Item = Pick<Property, 'type' | 'value' | 'indexed'> & Partial<Pick<Property, 'editable' | 'name'>>;

export function isContainer(item: Item) {
  return item.type === 'Array' || item.type === 'EmbeddedEntity';
}

function children(item: Item): Item[] {
  if (item.type === 'Array') {
    return (item.value as Item[]).map(child => ({ ...child, indexed: item.indexed }));
  }

  return [...(item.value as { properties: Property[] }).properties].sort((a, b) => a.name.localeCompare(b.name));
}

function prefix(item: Item) {
  return 'name' in item ? [item.name, item.type] : [item.type];
}

export function formattedJSON(item: Item, indent = ''): string {
  const rows = children(item).map(child => {
    const value = isContainer(child) ? formattedJSON(child, indent + '  ') : JSON.stringify(child.value);

    return indent + '  [' + [...prefix(child).map(field => JSON.stringify(field)), value].join(', ') + ']';
  });

  return rows.length ? '[\n' + rows.join(',\n') + '\n' + indent + ']' : '[]';
}

function structureError(item: Item, input: unknown): string | undefined {
  const items = children(item);
  const invalid = 'Keep the original names, types and element count.';

  if (!Array.isArray(input) || input.length !== items.length) {
    return invalid;
  }

  const named = new Map(items.map(child => [child.name, child]));

  for (const [index, row] of input.entries()) {
    if (!Array.isArray(row)) {
      return invalid;
    }

    const child = item.type === 'Array' ? items[index] : named.get(row[0]);
    named.delete(row[0]);

    const path = child?.name ?? '[' + index + ']';

    if (!child || row.length !== prefix(child).length + 1 || row.at(-2) !== child.type) {
      return path + ': ' + invalid;
    }

    const value = row.at(-1);

    if (isContainer(child)) {
      const error = structureError(child, value);

      if (error) {
        return path + ': ' + error;
      }

      continue;
    }

    if (canonicalJSON(value) === canonicalJSON(child.value)) {
      continue;
    }

    if (child.editable === false || !['String', 'Integer', 'Double', 'Boolean', 'Timestamp'].includes(child.type)
      || (child.type === 'Double' && !Number.isFinite(Number(child.value)))) {
      return path + ': Keep read-only values unchanged.';
    }

    if (typeof value !== (child.type === 'Boolean' ? 'boolean' : 'string')) {
      return path + ': ' + invalid;
    }

    const error = inputError(child, value);

    if (error) {
      return path + ': ' + error;
    }
  }
}

function canonicalJSON(value: unknown) {
  return JSON.stringify(value, (_, item) => {
    if (item && typeof item === 'object' && !Array.isArray(item)) {
      return Object.fromEntries(Object.keys(item).sort().map(key => [key, item[key]]));
    }

    return item;
  });
}
