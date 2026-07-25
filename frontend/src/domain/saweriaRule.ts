import type {EventRule, TriggerType} from '../types';

export type SaweriaSource = 'alert' | 'mediashare';
export type SaweriaAmountMode = 'any' | 'minimum' | 'exact' | 'range';

export const isSaweriaTrigger = (trigger: TriggerType): boolean =>
  trigger === 'saweria' || trigger === 'saweria-donation' || trigger === 'saweria-mediashare';

export const parseSaweriaRule = (trigger: TriggerType, condition: string) => {
  let sources: SaweriaSource[];
  let sourcesExplicitlySet = false;
  let amountCondition = condition.trim();
  if (trigger === 'saweria-donation') sources = ['alert'];
  else if (trigger === 'saweria-mediashare') sources = ['mediashare'];
  else {
    const separator = amountCondition.indexOf('|');
    if (separator >= 0) {
      sourcesExplicitlySet = true;
      const sourceText = amountCondition.slice(0, separator);
      amountCondition = amountCondition.slice(separator + 1);
      sources = sourceText.split('+').filter((value): value is SaweriaSource => value === 'alert' || value === 'mediashare');
    } else sources = ['alert', 'mediashare'];
  }
  if (!sources.length && !sourcesExplicitlySet) sources = ['alert', 'mediashare'];
  const [rawMode, minimum = '10000', maximum = '25000'] = amountCondition.split(':');
  const mode = (['any', 'minimum', 'exact', 'range'].includes(rawMode) ? rawMode : 'minimum') as SaweriaAmountMode;
  return {sources: [...new Set(sources)], mode, minimum, maximum};
};

export const serializeSaweriaRule = (sources: SaweriaSource[], mode: SaweriaAmountMode, minimum: string, maximum: string): string => {
  const ordered = (['alert', 'mediashare'] as SaweriaSource[]).filter((source) => sources.includes(source));
  const amount = mode === 'any' ? 'any' : mode === 'range' ? `range:${minimum}:${maximum}` : `${mode}:${minimum}`;
  return `${ordered.join('+')}|${amount}`;
};

export const saweriaSourceLabel = (sources: SaweriaSource[]): string => {
  if (sources.includes('alert') && sources.includes('mediashare')) return 'Saweria Alert + MediaShare';
  if (sources.includes('mediashare')) return 'Saweria MediaShare';
  return 'Saweria Alert';
};

export const formatSaweriaAmount = (mode: SaweriaAmountMode, minimum: string, maximum: string): string => {
  const format = (value: string) => `Rp${Math.max(0, Number(value) || 0).toLocaleString('id-ID')}`;
  if (mode === 'any') return 'Any amount';
  if (mode === 'exact') return `Exactly ${format(minimum)}`;
  if (mode === 'range') return `${format(minimum)}–${format(maximum)}`;
  return `At least ${format(minimum)}`;
};

export const matchesSaweriaEventRule = (rule: EventRule, source: SaweriaSource, amount: number): boolean => {
  if (!rule.active || !isSaweriaTrigger(rule.trigger)) return false;
  const parsed = parseSaweriaRule(rule.trigger, rule.condition);
  if (!parsed.sources.includes(source)) return false;
  const minimum = Math.max(0, Number(parsed.minimum) || 0);
  const maximum = Math.max(0, Number(parsed.maximum) || 0);
  if (parsed.mode === 'any') return true;
  if (parsed.mode === 'exact') return amount === minimum;
  if (parsed.mode === 'range') return amount >= minimum && amount <= maximum;
  return amount >= minimum;
};

export const suggestedSaweriaTestAmount = (rules: EventRule[], fallback = 10000): number => {
  const rule = rules.find((item) => item.active && isSaweriaTrigger(item.trigger)
    && parseSaweriaRule(item.trigger, item.condition).sources.includes('alert'))
    ?? rules.find((item) => item.active && isSaweriaTrigger(item.trigger));
  if (!rule) return fallback;
  const parsed = parseSaweriaRule(rule.trigger, rule.condition);
  if (parsed.mode === 'any') return fallback;
  const minimum = Number(parsed.minimum);
  return Number.isFinite(minimum) ? Math.max(0, minimum) : fallback;
};

const compactAmount = (value: string) => {
  const amount = Math.max(0, Number(value) || 0);
  const unit = amount >= 1_000_000_000 ? {divisor: 1_000_000_000, suffix: 'B'}
    : amount >= 1_000_000 ? {divisor: 1_000_000, suffix: 'M'}
      : amount >= 1_000 ? {divisor: 1_000, suffix: 'K'}
        : {divisor: 1, suffix: ''};
  const scaled = amount / unit.divisor;
  const precision = scaled < 100 && !Number.isInteger(scaled) ? 1 : 0;
  return `${scaled.toFixed(precision).replace(/\.0$/, '')}${unit.suffix}`;
};

export const formatSaweriaVisualAmount = (mode: SaweriaAmountMode, minimum: string, maximum: string): string => {
  if (mode === 'any') return 'ANY';
  if (mode === 'range') return `${compactAmount(minimum)}–${compactAmount(maximum)}`;
  return `${compactAmount(minimum)}${mode === 'minimum' ? '+' : ''}`;
};
