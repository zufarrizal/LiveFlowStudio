import {useCallback, useState} from 'react';

export function useAsyncAction<TBusy>(idle: TBusy) {
  const [busy, setBusy] = useState<TBusy>(idle);

  const run = useCallback(async <T,>(busyValue: TBusy, task: () => Promise<T>): Promise<T> => {
    setBusy(busyValue);
    try {
      return await task();
    } finally {
      setBusy(idle);
    }
  }, [idle]);

  return {busy, run};
}
