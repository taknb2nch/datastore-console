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
      if (!date || !(year >= 1 && year <= 9999) || !new Date(date).toISOString().startsWith(date)) {
        return 'Enter an RFC3339 timestamp with whole microseconds.';
      }
    }
  }
}
