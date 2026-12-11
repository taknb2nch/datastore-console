import type { components } from '../api/openapi.gen';

type Entity = components['schemas']['Entity'];

export function keyLabel(path: Entity['keyPath']): string {
  return path.map(part => `${part.kind}(${'id' in part ? part.id : JSON.stringify(part.name)})`).join(' / ');
}

export function valueLabel(value: unknown): string {
  return typeof value === 'string' ? value : JSON.stringify(value) ?? '';
}
