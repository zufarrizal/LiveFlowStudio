import {useCallback, useEffect, useRef, useState} from 'react';
import type {ToastItem} from '../types';
import {redactDiagnosticText} from '../lib/publicErrors';

const toastDurationMS = 3000;

export function useToasts() {
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const timers = useRef(new Map<string, number>());

  const dismiss = useCallback((id: string) => {
    const timer = timers.current.get(id);
    if (timer != null) window.clearTimeout(timer);
    timers.current.delete(id);
    setToasts((current) => current.filter((toast) => toast.id !== id));
  }, []);

  const notify = useCallback((title: string, detail: string) => {
    const toast = {id: crypto.randomUUID(), title: redactDiagnosticText(title), detail: redactDiagnosticText(detail)};
    setToasts((current) => [...current, toast]);
    timers.current.set(toast.id, window.setTimeout(() => dismiss(toast.id), toastDurationMS));
  }, [dismiss]);

  useEffect(() => () => {
    timers.current.forEach((timer) => window.clearTimeout(timer));
    timers.current.clear();
  }, []);

  return {toasts, notify, dismiss};
}
