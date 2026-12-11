import { useEffect, useState } from 'react';
import { readAPI, type ReadResponse, type ReadPath, type ReadURL } from './client';

type Result<T> =
  | { state: 'loading' }
  | { state: 'success'; data: T }
  | { state: 'error'; message: string };

export function useRead<Path extends ReadPath>(
  url: ReadURL<Path> | null,
  revision: number,
): Result<ReadResponse<Path>> {
  type Response = ReadResponse<Path>;
  const [completed, setCompleted] = useState<{
    url: string;
    revision: number;
    result: Result<Response>;
  }>();

  useEffect(() => {
    if (url === null) {
      return;
    }

    const requestURL = url;
    const controller = new AbortController();

    function finish(result: Result<Response>) {
      if (!controller.signal.aborted) {
        setCompleted({ url: requestURL, revision, result });
      }
    }

    readAPI<Path>(url, controller.signal).then(
      data => finish({ state: 'success', data }),
      (error: Error) => finish({ state: 'error', message: error.message }),
    );

    return () => controller.abort();
  }, [url, revision]);

  return completed?.url === url && completed.revision === revision
    ? completed.result
    : { state: 'loading' };
}
