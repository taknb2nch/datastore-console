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

class InputError extends Error {}

export function saveState(properties: Property[], drafts: ReadonlyMap<string, string | boolean>, loaded: boolean, pending: boolean) {
  const errors = new Map<string, string>();

  const changes = properties.flatMap(property => {
    let value = drafts.get(property.name);

    if (value === undefined || value === property.value) {
      return [];
    }

    let message;

    if (isContainer(property)) {
      try {
        const result = encodeInput(property, parseInput(String(value)));

        if (!result.changed) {
          return [];
        }

        value = JSON.stringify(result.value);
      } catch (error) {
        message = error instanceof InputError ? error.message : 'Enter valid JSON.';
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

export function formattedJSON(item: Item, indent = ''): string {
  if (item.type === 'Integer' || (item.type === 'Double' && Number.isFinite(Number(item.value)))) {
    return String(item.value);
  }

  if (!isContainer(item)) {
    return JSON.stringify(item.value, null, 2).replaceAll('\n', '\n' + indent);
  }

  const [open, close] = item.type === 'Array' ? '[]' : '{}';
  const next = indent + '  ';

  const rows = children(item).map(child => {
    const label = child.name === undefined ? '' : JSON.stringify(child.name) + ': ';

    return next + label + formattedJSON(child, next);
  });

  return rows.length ? open + '\n' + rows.join(',\n') + '\n' + indent + close : open + close;
}

class NumericToken {
  readonly source: string;

  constructor(source: string) {
    this.source = source;
  }
}

function parseInput(text: string): unknown {
  let keys = 0;

  // The reviver's source preserves digits even when the parsed Number has rounded.
  const input = JSON.parse(text, function (this: unknown, _key, value, context?: { source?: string }) {
    if (!Array.isArray(this)) {
      keys++;
    }

    if (typeof value === 'number') {
      if (!context?.source) {
        throw new InputError('Use a browser with JSON source support to edit numbers.');
      }

      return new NumericToken(context.source);
    }

    if (typeof value === 'string' && /[\uD800-\uDFFF]/u.test(value)) {
      throw new InputError('Enter valid Unicode.');
    }

    return value;
  });

  // JSON.parse collapses duplicate names. Count colons outside strings and
  // discount the synthetic root visited by the reviver.
  const members = text.replace(/"(?:[^"\\]|\\.)*"/g, '').split(':').length - 1;

  if (members !== keys - 1) {
    throw new InputError('Use each property name only once.');
  }

  return input;
}

// Compare decimal values independently of exponent notation and trailing zeros.
function decimal(source: string) {
  const [mantissa, exponent = '0'] = source.toLowerCase().split('e');
  const [whole, fraction = ''] = mantissa.split('.');
  const digits = (whole + fraction).replace(/^-?0*/, '');
  const sign = source.startsWith('-') ? '-' : '';

  if (!digits) {
    return sign + '0';
  }

  let end = digits.length;

  while (digits[end - 1] === '0') {
    end--;
  }

  const significant = digits.slice(0, end);

  return sign + significant + 'e' + (Number(exponent) - fraction.length + digits.length - significant.length);
}

function encodeInput(item: Item, input: unknown, path = '$'): { value: unknown; changed: boolean } {
  const invalid = new InputError(path + ': Keep the original names, types and element count.');

  if (isContainer(item)) {
    const items = children(item);
    const array = item.type === 'Array';

    if (!input || typeof input !== 'object' || input instanceof NumericToken ||
      Array.isArray(input) !== array || Object.keys(input).length !== items.length) {
      throw invalid;
    }

    let changed = false;

    const value = items.map((child, index) => {
      const key = child.name ?? index;

      if (!Object.hasOwn(input, key)) {
        throw invalid;
      }

      const result = encodeInput(child, (input as Record<string, unknown>)[key], path + '[' + JSON.stringify(key) + ']');
      changed ||= result.changed;

      return array ? [child.type, result.value] : [key, child.type, result.value];
    });

    return { value, changed };
  }

  const original = { value: item.value, changed: false };

  const readOnly = new InputError(path + ': Keep read-only values unchanged.');

  if (!['String', 'Integer', 'Double', 'Boolean', 'Timestamp'].includes(item.type)
    || (item.type === 'Double' && !Number.isFinite(Number(item.value)))) {
    if (!matchesOriginal(input, item.value)) {
      throw readOnly;
    }

    return original;
  }

  const numeric = item.type === 'Integer' || item.type === 'Double';
  const value = input instanceof NumericToken ? input.source : input;

  if (numeric !== (input instanceof NumericToken) || (typeof value !== 'string' && typeof value !== 'boolean')
    || typeof value !== typeof item.value) {
    throw invalid;
  }

  if (value === item.value) {
    return original;
  }

  const error = inputError(item, value);

  if (error) {
    throw new InputError(path + ': ' + error);
  }

  if (item.type === 'Integer' && value === '-0' && item.value === '0') {
    return original;
  }

  if (item.type === 'Double') {
    const normalized = decimal(String(value));

    if (normalized === decimal(String(item.value))) {
      return original;
    }

    const number = Number(value);

    if (normalized !== decimal(Object.is(number, -0) ? '-0' : String(number))) {
      throw new InputError(path + ': Enter a Double that round-trips without rounding.');
    }
  }

  if (item.editable === false) {
    throw readOnly;
  }

  return { value, changed: true };
}

function matchesOriginal(input: unknown, original: unknown): boolean {
  if (input instanceof NumericToken) {
    return typeof original === 'number' && decimal(input.source) === decimal(String(original));
  }

  if (!original || typeof original !== 'object') {
    return input === original;
  }

  if (!input || typeof input !== 'object' || Array.isArray(input) !== Array.isArray(original)
    || Object.keys(input).length !== Object.keys(original).length) {
    return false;
  }

  return Object.entries(original).every(([key, value]) =>
    Object.hasOwn(input, key) && matchesOriginal((input as Record<string, unknown>)[key], value));
}
