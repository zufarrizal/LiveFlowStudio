const smoothBehavior = (): ScrollBehavior => (
  window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth'
);

export const scrollElementIntoView = (elementId: string) => {
  document.getElementById(elementId)?.scrollIntoView({behavior: smoothBehavior(), block: 'start'});
};

export const scrollContainerToTop = (container: HTMLElement | null) => {
  container?.scrollTo({top: 0, behavior: smoothBehavior()});
};
