import {useCallback, useEffect, useRef, useState} from 'react';

export function useCountdown() {
  const [seconds, setSeconds] = useState(0);
  const timerRef = useRef<number | null>(null);

  const stop = useCallback(() => {
    if (timerRef.current !== null) {
      window.clearInterval(timerRef.current);
      timerRef.current = null;
    }
    setSeconds(0);
  }, []);

  const start = useCallback((durationSeconds: number) => {
    if (timerRef.current !== null) window.clearInterval(timerRef.current);
    const duration = Math.max(0, Math.ceil(durationSeconds));
    const deadline = Date.now() + duration * 1000;
    setSeconds(duration);
    timerRef.current = window.setInterval(() => {
      const remaining = Math.max(0, Math.ceil((deadline - Date.now()) / 1000));
      setSeconds(remaining);
      if (remaining === 0 && timerRef.current !== null) {
        window.clearInterval(timerRef.current);
        timerRef.current = null;
      }
    }, 200);
  }, []);

  useEffect(() => () => {
    if (timerRef.current !== null) window.clearInterval(timerRef.current);
  }, []);

  return {seconds, start, stop};
}
