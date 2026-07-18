import {renderOverlayJob} from './renderer';
import type {OverlayJob} from './types';

export class OverlayQueue {
  private readonly items: OverlayJob[] = [];
  private readonly seen = new Map<string, number>();
  private playing = false;
  private timer: number | undefined;

  constructor(
    private readonly stage: HTMLElement,
    private readonly screen: number,
    private limit = 20,
    private readonly onState?: (state: string) => void,
  ) {}

  setLimit(limit: number): void {
	if (!Number.isFinite(limit)) return;
	this.limit = Math.min(1000, Math.max(0, Math.trunc(limit)));
	const maximumWaiting = this.limit === 0 ? 1 : this.limit;
	while (this.items.length > maximumWaiting) this.items.shift();
  }

  enqueue(job: OverlayJob): void {
    if (job.screen !== this.screen || this.isDuplicate(job.id)) return;
    const maximumWaiting = this.limit === 0 ? 1 : this.limit;
    if (this.items.length >= maximumWaiting) this.items.shift();
    this.items.push(job);
    this.onState?.(`Queued ${this.items.length}`);
    this.playNext();
  }

  clear(): void {
    this.items.length = 0;
    this.playing = false;
    if (this.timer != null) window.clearTimeout(this.timer);
    this.timer = undefined;
    this.stage.replaceChildren();
    this.onState?.('Ready');
  }

  private isDuplicate(id: string): boolean {
    const now = Date.now();
    for (const [knownID, expiresAt] of this.seen) {
      if (expiresAt <= now) this.seen.delete(knownID);
    }
    if (this.seen.has(id)) return true;
    this.seen.set(id, now + 10 * 60_000);
    return false;
  }

  private playNext(): void {
    if (this.playing) return;
    const job = this.items.shift();
    if (!job) {
      this.onState?.('Ready');
      return;
    }
    this.playing = true;
    this.onState?.('Playing');
    renderOverlayJob(this.stage, job);
    this.timer = window.setTimeout(() => {
      this.stage.replaceChildren();
      this.playing = false;
      this.timer = undefined;
      this.playNext();
    }, job.duration * 1000);
  }
}
