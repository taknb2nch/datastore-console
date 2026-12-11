import type { paths } from './openapi.gen';

export type ReadPath = '/status' | '/namespaces' | '/kinds' | '/entities' | '/entity';
type Query<Path extends ReadPath> = NonNullable<paths[Path]['get']['parameters']['query']>;
export type ReadResponse<Path extends ReadPath> = paths[Path]['get']['responses'][200]['content']['application/json'];

export type ReadURL<Path extends ReadPath> = `/api${Path}` | `/api${Path}?${string}`;

export function readURL<Path extends ReadPath>(path: Path, query?: Query<Path>): ReadURL<Path> {
  const parameters = new URLSearchParams();

  for (const [name, value] of Object.entries(query ?? {})) {
    if (value !== undefined) {
      parameters.set(name, String(value));
    }
  }

  const search = parameters.toString();

  return search ? `/api${path}?${search}` : `/api${path}`;
}

export async function readAPI<Path extends ReadPath>(url: ReadURL<Path>, signal: AbortSignal): Promise<ReadResponse<Path>> {
  return requestJSON(url, { signal, cache: 'no-store' });
}

type PatchRequest = paths['/entity']['patch']['requestBody']['content']['application/json'];

export function patchEntity(url: ReadURL<'/entity'>, body: PatchRequest): Promise<ReadResponse<'/entity'>> {
  return requestJSON(url, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

async function requestJSON<T>(url: string, options: RequestInit): Promise<T> {
  const response = await fetch(url, options);

  if (!response.ok) {
    const body = await response.json().catch(() => undefined);
    const message: unknown = body?.error?.message;

    throw new Error(typeof message === 'string' ? message : `Request failed (HTTP ${response.status}).`);
  }

  return await response.json();
}
