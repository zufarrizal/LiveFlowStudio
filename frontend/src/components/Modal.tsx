import type {ReactNode} from 'react';
import {X} from 'lucide-react';
import {createPortal} from 'react-dom';

type ModalProps = {
  title: string;
  children: ReactNode;
  onClose: () => void;
  footer?: ReactNode;
  className?: string;
  closeDisabled?: boolean;
};

export function Modal({title, children, onClose, footer, className = '', closeDisabled = false}: ModalProps) {
  return createPortal(
    <div className="modal-backdrop" role="presentation">
      <section className={`modal-card ${className}`} role="dialog" aria-modal="true" aria-label={title}>
        <header className="modal-header">
          <h2>{title}</h2>
          <button aria-label="Close modal" disabled={closeDisabled} onClick={onClose} type="button"><X size={22}/></button>
        </header>
        <div className="modal-body">{children}</div>
        {footer && <footer className="modal-footer">{footer}</footer>}
      </section>
    </div>,
    document.body,
  );
}
