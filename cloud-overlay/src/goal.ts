import type {GoalMetric, GoalState} from './types';

const numberFormat = new Intl.NumberFormat('en-US');

export function renderGoal(stage: HTMLElement, goal: GoalState): void {
  const previousMetric = stage.dataset.goalMetric;
  const previousStyle = Number(stage.dataset.goalStyle);
  const storedProgress = Number(stage.dataset.goalProgress);
  const hasPreviousProgress = previousMetric === goal.metric && Number.isFinite(storedProgress);
  const wasHidden = stage.dataset.goalHidden === 'true';
  stage.replaceChildren();
  stage.dataset.mode = 'goal';
  if (goal.hidden) {
    stage.dataset.goalHidden = 'true';
    return;
  }
  delete stage.dataset.goalHidden;

  const percentage = Math.min(100, Math.max(0, goal.current / Math.max(1, goal.target) * 100));
  const progressChanged = wasHidden || !hasPreviousProgress || Math.abs(storedProgress - percentage) > 0.001;
  const styleChanged = previousStyle !== goal.style;
  stage.dataset.goalMetric = goal.metric;
  stage.dataset.goalStyle = String(goal.style);
  stage.dataset.goalProgress = String(percentage);
  const widget = document.createElement('section');
  widget.className = `goal-widget goal-style-${goal.style}${goal.appearance.parallelogram ? ' goal-parallelogram' : ''}${progressChanged || styleChanged ? ' goal-updating' : ''}`;
  widget.style.setProperty('--goal-background', goal.appearance.backgroundColor);
  widget.style.setProperty('--goal-font', goal.appearance.font);
  widget.style.setProperty('--goal-font-color', goal.appearance.fontColor);
  widget.style.setProperty('--goal-percentage-color', goal.appearance.percentageColor);
  widget.style.setProperty('--goal-progress-color', goal.appearance.progressColor);
  widget.style.setProperty('--goal-remaining-color', goal.appearance.remainingColor);
  widget.style.setProperty('--goal-font-size', `${goal.appearance.fontSize}px`);
  widget.style.setProperty('--goal-row-gap', `${4 + goal.appearance.lineSpacing / 20}px`);
  widget.style.setProperty('--goal-letter-spacing', `${(goal.appearance.letterSpacing - 50) / 20}px`);
  widget.dataset.variation = goal.appearance.variation;

  const header = document.createElement('div');
  header.className = 'goal-header';
  if (goal.appearance.showTitle) {
    const title = document.createElement('div');
    title.className = 'goal-title';
    title.textContent = goal.title;
    header.append(title);
  }

  const detail = document.createElement('div');
  detail.className = 'goal-detail';
  const current = document.createElement('strong');
  current.className = 'goal-current';
  current.textContent = numberFormat.format(goal.current);
  const separator = document.createElement('span');
  separator.className = 'goal-separator';
  separator.textContent = '/';
  const target = document.createElement('strong');
  target.className = 'goal-target';
  target.textContent = numberFormat.format(goal.target);
  detail.append(current, separator, target);
  if (goal.unit) {
    const unit = document.createElement('span');
    unit.className = 'goal-unit';
    unit.textContent = goal.unit;
    detail.append(unit);
  }
  header.append(detail);

  const progress = document.createElement('div');
  progress.className = 'goal-progress';
  const fill = document.createElement('div');
  fill.className = 'goal-progress-fill';
  fill.style.width = `${progressChanged ? (hasPreviousProgress ? storedProgress : 0) : percentage}%`;
  const percent = document.createElement('strong');
  percent.className = 'goal-percentage';
  percent.textContent = `${Math.round(percentage)}%`;
  progress.append(fill, percent);

  widget.append(header, progress);
  stage.append(widget);
  if (progressChanged) {
    requestAnimationFrame(() => requestAnimationFrame(() => {
      fill.style.width = `${percentage}%`;
    }));
  }
}

export function demoGoal(metric: GoalMetric): GoalState {
  const labels: Record<GoalMetric, [string, string, string]> = {
    likes: ['Likes', 'Like Goal', 'Likes'], shares: ['Shares', 'Share Goal', 'Shares'],
    follows: ['Follows', 'New Followers', 'Follows'], viewers: ['Viewer Count', 'Viewer Goal', 'Viewers'],
    coins: ['Coins Earned', 'Earned Coins', 'Coins'], points: ['Channel Points Earned', 'Earned Points', 'Points'],
    subscribers: ['New Subscribers', 'Sub Goal', 'Subscribers'], custom1: ['Custom Goal 1', 'Your Title', ''],
    custom2: ['Custom Goal 2', 'Your Title', ''], custom3: ['Custom Goal 3', 'Your Title', ''],
  };
  const [label, title, unit] = labels[metric];
  return {
    metric, label, title, unit, current: 64, target: 100, active: true, style: 1, hidden: false,
    appearance: {
      font: 'Exo 2', fontSize: 50, lineSpacing: 80, letterSpacing: 50, variation: 'default',
      backgroundColor: 'rgba(23, 139, 189, 0.6)', fontColor: '#d6eaff', percentageColor: '#d6eaff',
      progressColor: '#941e41', remainingColor: '#5ab1d6', showTitle: true, parallelogram: true,
    },
  };
}
