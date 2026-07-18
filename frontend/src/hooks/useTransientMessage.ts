import {useCallback, useEffect, useRef, useState} from 'react';

const defaultDurationMS = 3000;

export function useTransientMessage(durationMS = defaultDurationMS) {
  const [message, setMessageState] = useState('');
  const timeout = useRef<number | null>(null);

  const setMessage = useCallback((nextMessage: string) => {
    if (timeout.current !== null) window.clearTimeout(timeout.current);
    setMessageState(nextMessage);
    timeout.current = nextMessage ? window.setTimeout(() => {
      setMessageState('');
      timeout.current = null;
    }, durationMS) : null;
  }, [durationMS]);

  useEffect(() => () => {
    if (timeout.current !== null) window.clearTimeout(timeout.current);
  }, []);

  return [message, setMessage] as const;
}
