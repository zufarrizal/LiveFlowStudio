import type {ActionItem} from '../../types';

type EffectSettings = NonNullable<ActionItem['effectSettings']>;
type SettingChange = (key: string, value: string | number | boolean) => void;

type Props = {
  settings: EffectSettings;
  onSettingChange: SettingChange;
};

const minecraftVariables = [
  {token: '{username}', description: 'TikTok username without @'},
  {token: '{nickname}', description: 'TikTok display name'},
  {token: '{comment}', description: 'TikTok comment text'},
  {token: '{donator}', description: 'Saweria donor name'},
  {token: '{amount}', description: 'Saweria donation amount'},
  {token: '{currency}', description: 'Saweria currency code'},
  {token: '{message}', description: 'Saweria donation message'},
  {token: '{mediatype}', description: 'Saweria MediaShare type'},
  {token: '{mediatitle}', description: 'Saweria MediaShare title'},
  {token: '{mediaurl}', description: 'Saweria MediaShare video URL'},
  {token: '{giftname}', description: 'Name of the received gift'},
  {token: '{giftcount}', description: 'Gift quantity or combo count'},
];

export function WebhookEffectConfig({settings, onSettingChange}: Props) {
  return <div className="conditional-config"><label>WebHook URL<input value={String(settings.webhook ?? '')} onChange={(event) => onSettingChange('webhook', event.target.value)} placeholder="https://..."/></label></div>;
}

export function MinecraftEffectConfig({settings, onSettingChange}: Props) {
  return <div className="conditional-config stacked">
    <label>Minecraft Commands<textarea value={String(settings.minecraft ?? '')} onChange={(event) => onSettingChange('minecraft', event.target.value)} placeholder={'say Welcome {username}\ntime set day'}/><small>Enter one command per line. Commands run sequentially from top to bottom.</small></label>
    <div className="minecraft-variable-help">
      <strong>Available event variables</strong>
      <div className="minecraft-variable-list">{minecraftVariables.map((variable) => <div key={variable.token}><code>{variable.token}</code><span>{variable.description}</span></div>)}</div>
      <small>All variables can be used anywhere in a Minecraft command, including the command name and arguments. Event values cannot add a new command line.</small>
    </div>
  </div>;
}

export function GoalEffectConfig({settings, onSettingChange}: Props) {
  return <div className="conditional-config">
    <label>Goal<select value={String(settings.goalMetric ?? 'custom1')} onChange={(event) => onSettingChange('goalMetric', event.target.value)}><option value="custom1">Custom Goal 1</option><option value="custom2">Custom Goal 2</option><option value="custom3">Custom Goal 3</option></select></label>
    <label>Operation<select value={String(settings.goalOperation ?? 'add')} onChange={(event) => onSettingChange('goalOperation', event.target.value)}><option value="add">Increase Progress by</option><option value="subtract">Decrease Progress by</option><option value="set">Set Progress to</option><option value="reset">Reset Progress</option></select></label>
    <label>Value<input type="number" min="0" value={Number(settings.goalValue ?? 1)} onChange={(event) => onSettingChange('goalValue', Number(event.target.value))}/></label>
  </div>;
}
