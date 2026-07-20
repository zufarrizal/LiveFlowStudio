export function hasWailsRuntime(): boolean {
  return Boolean((window as typeof window & {go?: unknown}).go);
}
