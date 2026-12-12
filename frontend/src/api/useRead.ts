import { useEffect, useState } from 'react';
import { readAPI, type ReadResponse, type ReadPath, type ReadURL } from './client';
import { readResult, type Completed } from './readResult';

export function useRead<Path extends ReadPath>(
  url: ReadURL<Path> | null,
  revision: number,
) {
  type Response = ReadResponse<Path>;
  const [completed, setCompleted] = useState<Completed<Response>>();

  useEffect(() => {
    if (url === null) {
      return;
    }

    const requestURL = url;
    const controller = new AbortController();

    function finish(result: Completed<Response>['result']) {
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

  return readResult(completed, url, revision);
}
