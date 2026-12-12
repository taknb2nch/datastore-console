type Completed<T> = {
  url: string;
  revision: number;
  result: { state: 'success'; data: T } | { state: 'error'; message: string };
};

export function readResult<T>(completed: Completed<T> | undefined, url: string | null, revision: number) {
  if (completed?.url === url && completed.revision === revision) {
    return completed.result;
  }

  const previous = completed?.result.state === 'success' ? completed.result.data : undefined;

  return { state: 'loading' as const, previous };
}

export type { Completed };
