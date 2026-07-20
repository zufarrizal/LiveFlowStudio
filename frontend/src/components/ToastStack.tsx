import {Check, X} from 'lucide-react';
import type {ToastItem} from '../types';

export function ToastStack({items, onDismiss}: {items: ToastItem[]; onDismiss: (id: string) => void}) {
  return <div className="toast-stack" aria-live="polite">
    {items.map((toast) => <div className="toast" key={toast.id}>
      <Check size={16}/>
      <span><strong>{toast.title}</strong><small>{toast.detail}</small></span>
      <button aria-label="Dismiss notification" onClick={() => onDismiss(toast.id)} type="button"><X size={14}/></button>
    </div>)}
  </div>;
}
