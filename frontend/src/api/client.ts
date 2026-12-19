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

type DeleteRequest = paths['/entities/delete']['post']['requestBody']['content']['application/json'];
type MatchingRequest = paths['/entities/delete-matching']['post']['requestBody']['content']['application/json'];
type DeleteAllRequest = paths['/entities/delete-all']['post']['requestBody']['content']['application/json'];
type DeleteQuery = NonNullable<paths['/entities/delete']['post']['parameters']['query']>;

export async function deleteEntity(url: ReadURL<'/entity'>): Promise<void> {
  await request(url, { method: 'DELETE' });
}

export function deleteSelectedEntities(query: DeleteQuery, body: DeleteRequest): Promise<void> {
  const parameters = new URLSearchParams({ namespace: query.namespace ?? '', kind: query.kind });

  return postDelete(`/api/entities/delete?${parameters}`, body);
}

export function deleteAllEntities(body: DeleteAllRequest): Promise<void> {
  return postDelete('/api/entities/delete-all', body);
}

export function deleteMatchingEntities(body: MatchingRequest): Promise<void> {
  return postDelete('/api/entities/delete-matching', body);
}

async function postDelete(url: string, body: DeleteRequest | DeleteAllRequest | MatchingRequest): Promise<void> {
  await request(url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

async function requestJSON<T>(url: string, options: RequestInit): Promise<T> {
  const response = await request(url, options);

  return await response.json();
}

async function request(url: string, options: RequestInit): Promise<Response> {
  const response = await fetch(url, options);

  if (!response.ok) {
    const body = await response.json().catch(() => undefined);
    const message: unknown = body?.error?.message;

    throw new Error(typeof message === 'string' ? message : `Request failed (HTTP ${response.status}).`);
  }

  return response;
}
