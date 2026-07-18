import {renderOverlayJob} from './renderer';
import type {OverlayJob} from './types';

export type OverlayQueueState = {status: 'ready' | 'queued' | 'playing'; queueDepth: number};

export class OverlayQueue {
  private readonly items: OverlayJob[] = [];
  private readonly seen = new Map<string, number>();
  private playing = false;
  private timer: number | undefined;
  private cleanupRender: (() => void) | undefined;

  constructor(
    private readonly stage: HTMLElement,
    private readonly screen: number,
    private limit = 20,
    private readonly onState?: (state: OverlayQueueState) => void,
  ) {}

  setLimit(limit: number): void {
    if (!Number.isFinite(limit)) return;
    this.limit = Math.min(1000, Math.max(0, Math.trunc(limit)));
    const maximumWaiting = this.limit === 0 ? 1 : this.limit;
    while (this.items.length > maximumWaiting) this.items.shift();
    this.emitState();
  }

  enqueue(job: OverlayJob): void {
    if (job.screen !== this.screen || this.isDuplicate(job.id)) return;
    const maximumWaiting = this.limit === 0 ? 1 : this.limit;
    if (this.items.length >= maximumWaiting) this.items.shift();
    this.items.push(job);
    this.emitState();
    this.playNext();
  }

  clear(): void {
    this.items.length = 0;
    this.playing = false;
    if (this.timer != null) window.clearTimeout(this.timer);
    this.timer = undefined;
    this.cleanupCurrentRender();
    this.stage.replaceChildren();
    this.emitState();
  }

  snapshot(): OverlayQueueState {
    return {status: this.playing ? 'playing' : this.items.length > 0 ? 'queued' : 'ready', queueDepth: this.items.length};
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
      this.emitState();
      return;
    }
    this.playing = true;
    this.emitState();
    this.cleanupRender = renderOverlayJob(this.stage, job);
    this.timer = window.setTimeout(() => {
      this.cleanupCurrentRender();
      this.stage.replaceChildren();
      this.playing = false;
      this.timer = undefined;
      this.playNext();
    }, job.duration * 1000);
  }

  private cleanupCurrentRender(): void {
    this.cleanupRender?.();
    this.cleanupRender = undefined;
  }

  private emitState(): void {
    this.onState?.(this.snapshot());
  }
}
