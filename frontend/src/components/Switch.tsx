type SwitchProps = {
  checked: boolean;
  onChange: (value: boolean) => void;
  label: string;
  compact?: boolean;
};

export function Switch({checked, onChange, label, compact}: SwitchProps) {
  return (
    <button
      aria-checked={checked}
      aria-label={label}
      className={`switch ${checked ? 'checked' : ''} ${compact ? 'compact' : ''}`}
      onClick={() => onChange(!checked)}
      role="switch"
      type="button"
    >
      <span/>
    </button>
  );
}
