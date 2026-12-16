import {eventVariableDefinitions, findUnknownEventVariable, isValidWebhookURLTemplate} from '../../domain/actionEffects';
import type {ActionItem} from '../../types';

type EffectSettings = NonNullable<ActionItem['effectSettings']>;
type SettingChange = (key: string, value: string | number | boolean) => void;

type Props = {
  settings: EffectSettings;
  onSettingChange: SettingChange;
};

const webhookMethods = ['POST', 'GET', 'PUT', 'PATCH', 'DELETE'] as const;

function EventVariablesHelp({note}: {note: string}) {
  return <div className="minecraft-variable-help">
    <strong>Available event variables</strong>
    <div className="minecraft-variable-list">{eventVariableDefinitions.map((variable) => <div key={variable.token}><code>{variable.token}</code><span>{variable.description}</span></div>)}</div>
    <small>{note}</small>
  </div>;
}

export function WebhookEffectConfig({settings, onSettingChange}: Props) {
  const urlValue = String(settings.webhook ?? '');
  const methodValue = String(settings.webhookMethod ?? 'POST').toUpperCase() || 'POST';
  const bodyValue = String(settings.webhookBody ?? '');
  const unknownURLVariable = findUnknownEventVariable(urlValue);
  const unknownBodyVariable = findUnknownEventVariable(bodyValue);
  const urlInvalid = Boolean(urlValue.trim()) && !isValidWebhookURLTemplate(urlValue);

  let urlHint = 'Supports event variables in the URL path or query parameters.';
  let urlHasError = false;
  if (unknownURLVariable) {
    urlHint = `Unknown event variable ${unknownURLVariable}. Use one of the variables listed below.`;
    urlHasError = true;
  } else if (urlInvalid) {
    urlHint = 'Enter a valid http:// or https:// URL without variables in the host.';
    urlHasError = true;
  }

  let bodyHint = methodValue === 'GET'
    ? 'GET requests omit the request body when sent.'
    : 'Supports JSON or plain text. Event variables in JSON payloads are escaped automatically.';
  let bodyHasError = false;
  if (unknownBodyVariable) {
    bodyHint = `Unknown event variable ${unknownBodyVariable}. Use one of the variables listed below.`;
    bodyHasError = true;
  }

  return <div className="conditional-config stacked">
    <div className="webhook-request-row">
      <label>Method<select value={methodValue} onChange={(event) => onSettingChange('webhookMethod', event.target.value)}>{webhookMethods.map((method) => <option key={method} value={method}>{method}</option>)}</select></label>
      <label>WebHook URL<input value={urlValue} onChange={(event) => onSettingChange('webhook', event.target.value)} placeholder="https://example.com/webhook?user={username}"/><small className={`audio-save-hint${urlHasError ? ' error' : ''}`}>{urlHint}</small></label>
    </div>
    <label>Request Body (optional)<textarea value={bodyValue} onChange={(event) => onSettingChange('webhookBody', event.target.value)} placeholder={'{"username": "{username}", "gift": "{giftname}", "count": {giftcount}}'}/><small className={`audio-save-hint${bodyHasError ? ' error' : ''}`}>{bodyHint}</small></label>
    <EventVariablesHelp note="All variables can be used in the WebHook URL (path or query) and Request Body. Values in URLs are URL-encoded, and values in JSON bodies are escaped automatically."/>
  </div>;
}

export function MinecraftEffectConfig({settings, onSettingChange}: Props) {
  return <div className="conditional-config stacked">
    <label>Minecraft Commands<textarea value={String(settings.minecraft ?? '')} onChange={(event) => onSettingChange('minecraft', event.target.value)} placeholder={'say Welcome {username}\ntime set day'}/><small>Enter one command per line. Commands run sequentially from top to bottom.</small></label>
    <EventVariablesHelp note="All variables can be used anywhere in a Minecraft command, including the command name and arguments. Event values cannot add a new command line."/>
  </div>;
}

export function GoalEffectConfig({settings, onSettingChange}: Props) {
  return <div className="conditional-config">
    <label>Goal<select value={String(settings.goalMetric ?? 'custom1')} onChange={(event) => onSettingChange('goalMetric', event.target.value)}><option value="custom1">Custom Goal 1</option><option value="custom2">Custom Goal 2</option><option value="custom3">Custom Goal 3</option></select></label>
    <label>Operation<select value={String(settings.goalOperation ?? 'add')} onChange={(event) => onSettingChange('goalOperation', event.target.value)}><option value="add">Increase Progress by</option><option value="subtract">Decrease Progress by</option><option value="set">Set Progress to</option><option value="reset">Reset Progress</option></select></label>
    <label>Value<input type="number" min="0" value={Number(settings.goalValue ?? 1)} onChange={(event) => onSettingChange('goalValue', Number(event.target.value))}/></label>
  </div>;
}
