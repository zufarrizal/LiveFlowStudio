import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {searchCatalogItems} from '../src/lib/catalogSearch.ts';
import {matchesSaweriaEventRule, suggestedSaweriaTestAmount} from '../src/domain/saweriaRule.ts';
import {telegramBotURL, telegramProductURL} from '../src/lib/telegramLinks.ts';
import {publicErrorMessage, redactDiagnosticText, redactSensitiveText, sanitizePublicText} from '../src/lib/publicErrors.ts';
import {activeActionEffects} from '../src/types.ts';
import {validateActionEffectSettings} from '../src/domain/actionEffects.ts';
import {actionExecutionReducer, initialActionExecutionState, mergeExecutionSnapshot, reconcileEffectEvent, reconcileExecutionEvent, reconcilePendingEffect} from '../src/domain/actionExecution.ts';

const items = [
  {id: '100', name: 'Community Gift', coins: 1, imageUrl: ''},
  {id: '101', name: 'Heart Me', coins: 1, imageUrl: ''},
  {id: '102', name: 'Heart Me', coins: 1, imageUrl: ''},
  {id: '103', name: 'My First Rose', coins: 1, imageUrl: ''},
  {id: '5655', name: 'Rose', coins: 1, imageUrl: ''},
  {id: '106', name: 'Rosa', coins: 10, imageUrl: ''},
];
const namesFor = (query) => searchCatalogItems(items, query).map(({name}) => name);

assert.deepEqual(namesFor('ros'), ['My First Rose', 'Rose', 'Rosa']);
assert.deepEqual(namesFor('heart'), ['Heart Me', 'Heart Me']);
assert.deepEqual(namesFor('community'), ['Community Gift']);
assert.deepEqual(namesFor('id 5655'), ['Rose']);
assert.deepEqual(namesFor('diamond 10'), ['Rosa']);
assert.deepEqual(namesFor('unrelated'), []);

const saweriaRules = [
  {id: 'alert', active: true, trigger: 'saweria', condition: 'alert|exact:1000'},
  {id: 'media', active: true, trigger: 'saweria', condition: 'mediashare|range:5000:15000'},
];
assert.equal(suggestedSaweriaTestAmount(saweriaRules), 1000);
assert.equal(suggestedSaweriaTestAmount([{id: 'zero', active: true, trigger: 'saweria', condition: 'alert|exact:0'}]), 0);
assert.equal(matchesSaweriaEventRule(saweriaRules[0], 'alert', 1000), true);
assert.equal(matchesSaweriaEventRule(saweriaRules[0], 'alert', 10000), false);
assert.equal(matchesSaweriaEventRule(saweriaRules[0], 'mediashare', 1000), false);
assert.equal(matchesSaweriaEventRule(saweriaRules[1], 'mediashare', 10000), true);

assert.equal(telegramBotURL('@ZalDigitalBot'), 'https://t.me/ZalDigitalBot');
assert.equal(telegramBotURL(' ZalDigitalBot '), 'https://t.me/ZalDigitalBot');
assert.equal(telegramBotURL('https://example.com'), '');
assert.equal(telegramProductURL('@ZalDigitalBot', 12), 'https://t.me/ZalDigitalBot?start=product_12');
assert.equal(telegramProductURL('https://example.com', 12), '');
assert.equal(telegramProductURL('ZalDigitalBot', 0), '');

const leakedTransportError = 'Post "https://private-project.example/auth?access_token=top-secret": dial tcp: no such host';
const publicTransportError = publicErrorMessage(leakedTransportError);
assert.equal(publicTransportError, 'The service could not be reached. Check your internet connection and try again.');
assert.doesNotMatch(publicTransportError, /private-project|top-secret|https:\/\//);
const redactedCredentialError = redactSensitiveText('Bearer eyJabc.def.ghi api_key=sb_secret_example');
assert.doesNotMatch(redactedCredentialError, /eyJabc|sb_secret_example/);
const redactedHeaders = redactSensitiveText("Authorization: Basic dXNlcjpwYXNz\nCookie: session=customer-cookie\nsession_token='token with spaces'");
assert.doesNotMatch(redactedHeaders, /dXNlcjpwYXNz|customer-cookie|token with spaces/);
assert.match(redactSensitiveText(String.raw`Export saved to C:\Users\Customer\Documents\LiveFlow.json`), /C:\\Users\\Customer/);
assert.doesNotMatch(redactDiagnosticText(String.raw`open C:\Users\Customer\AppData\Local\LiveFlowStudio\app.db: denied`), /Customer|AppData/);
const sanitizedArchitecture = sanitizePublicText('Supabase authorization failed while the Cloudflare realtime publisher saved SQLite state from the Wails backend.');
assert.doesNotMatch(sanitizedArchitecture, /Supabase|Cloudflare|publisher|SQLite|Wails|backend/i);
assert.match(sanitizedArchitecture, /account verification|online overlay connection|local storage|desktop application/i);

assert.deepEqual(activeActionEffects({effects: ['picture', 'audio', 'video'], disabledEffects: ['picture', 'video']}), ['audio']);
assert.deepEqual(activeActionEffects({effects: ['audio'], disabledEffects: []}), ['audio']);
assert.deepEqual(validateActionEffectSettings(['audio'], {audioAsset: 'standalone.mp3'}), []);
assert.deepEqual(validateActionEffectSettings(['goal'], {}), []);
assert.deepEqual(validateActionEffectSettings([], {}), []);

const executionAt = (jobId, status, updatedAt, effectTypes = ['audio']) => ({
  jobId, actionId: `action-${jobId}`, actionName: jobId, status, target: 'Local audio', detail: status,
  effectTypes, createdAt: '2026-08-10T01:00:00Z', updatedAt,
});
const effectAt = (jobId, effectIndex, status, updatedAt) => ({
  jobId, effectIndex, effect: 'audio', label: 'Play a Local Sound', status, target: 'Local audio', detail: status, updatedAt,
});
let executionViews = mergeExecutionSnapshot([], [{
  execution: executionAt('job-1', 'success', '2026-08-10T01:00:03Z', ['audio', 'audio']),
  effects: [effectAt('job-1', 0, 'success', '2026-08-10T01:00:02Z'), effectAt('job-1', 1, 'failed', '2026-08-10T01:00:02Z')],
}]);
assert.equal(executionViews.length, 1);
assert.deepEqual(executionViews[0].effects.map(({effectIndex, status}) => [effectIndex, status]), [[0, 'success'], [1, 'failed']]);
executionViews = reconcileExecutionEvent(executionViews, executionAt('job-1', 'running', '2026-08-10T01:00:04Z', ['audio', 'audio']));
assert.equal(executionViews[0].status, 'success');
executionViews = mergeExecutionSnapshot(executionViews, [{execution: executionAt('job-1', 'queued', '2026-08-10T01:00:01Z'), effects: []}]);
assert.equal(executionViews[0].status, 'success');
executionViews = reconcileEffectEvent(executionViews, effectAt('job-1', 1, 'success', '2026-08-10T01:00:04Z'));
assert.equal(executionViews[0].effects[1].status, 'success');
let pendingEffects = reconcilePendingEffect([], effectAt('job-pending', 0, 'running', '2026-08-10T01:00:01Z'));
pendingEffects = reconcilePendingEffect(pendingEffects, effectAt('job-pending', 0, 'success', '2026-08-10T01:00:02Z'));
assert.equal(pendingEffects[0].status, 'success');
const manyRecords = Array.from({length: 20}, (_, index) => ({
  execution: executionAt(`job-${index + 10}`, 'success', `2026-08-10T01:01:${String(index).padStart(2, '0')}Z`), effects: [],
})).reverse();
assert.equal(mergeExecutionSnapshot([], manyRecords).length, 15);
const liveDuringSnapshot = reconcileExecutionEvent([], executionAt('live-job', 'running', '2026-08-10T01:02:59Z'));
const mergedWithStaleSnapshot = mergeExecutionSnapshot(liveDuringSnapshot, manyRecords);
assert.equal(mergedWithStaleSnapshot.length, 15);
assert.equal(mergedWithStaleSnapshot.some(({jobId}) => jobId === 'live-job'), true);
let reducerState = actionExecutionReducer(initialActionExecutionState, {type: 'effect', item: effectAt('buffered-job', 0, 'success', '2026-08-10T01:03:02Z')});
assert.equal(Object.keys(reducerState.pendingEffects).length, 1);
reducerState = actionExecutionReducer(reducerState, {type: 'execution', item: executionAt('buffered-job', 'success', '2026-08-10T01:03:03Z')});
assert.equal(Object.keys(reducerState.pendingEffects).length, 0);
assert.equal(reducerState.items[0].effects[0].status, 'success');
assert.deepEqual(actionExecutionReducer(reducerState, {type: 'clear'}), initialActionExecutionState);

const appShellSource = readFileSync(new URL('../src/components/AppShell.tsx', import.meta.url), 'utf8');
const appSource = readFileSync(new URL('../src/App.tsx', import.meta.url), 'utf8');
const setupSource = readFileSync(new URL('../src/pages/SetupPage.tsx', import.meta.url), 'utf8');
const adminAppSource = readFileSync(new URL('../../admin-app/frontend/src/App.tsx', import.meta.url), 'utf8');
const shopSource = readFileSync(new URL('../src/pages/ShopPage.tsx', import.meta.url), 'utf8');
const keystrokeSource = readFileSync(new URL('../src/components/action-effects/KeystrokeEffectConfig.tsx', import.meta.url), 'utf8');
const actionEditorSource = readFileSync(new URL('../src/components/ActionEditorModal.tsx', import.meta.url), 'utf8');
const commandEffectSource = readFileSync(new URL('../src/components/action-effects/CommandEffectConfigs.tsx', import.meta.url), 'utf8');
assert.match(appShellSource, /Refresh gifts/);
assert.match(appSource, /onConfigurationImported=\{tiktokCatalog\.refresh\}/);
assert.match(appSource, /MANUAL_TEST_DELAY_SECONDS = 5/);
assert.match(appSource, /MANUAL_TEST_MAX_COUNT = 100/);
assert.match(appSource, /trigger === 'gift-specific'/);
assert.match(appSource, /simulationCountdown\.seconds/);
assert.match(appSource, /ExecuteActionRepeated/);
assert.match(appSource, /SimulateGiftCombo/);
assert.match(appSource, /random 0\.2-1\.0 second input intervals/);
assert.match(appSource, /ListActionExecutions/);
assert.match(appSource, /visibilitychange/);
assert.match(setupSource, /onConfigurationImported\(\)/);
assert.match(setupSource, /Remove saved key/);
assert.match(setupSource, /Saved securely/);
assert.match(setupSource, /minecraftKey: 'change_me'/);
assert.match(setupSource, /serverTap \|\| showPassword \? 'text' : 'password'/);
assert.match(setupSource, /The saved key remains visible/);
assert.doesNotMatch(adminAppSource, /Live@3Flow|defaultUserPassword/);
assert.match(adminAppSource, /Set a unique replacement password/);
assert.match(shopSource, /Store Support/);
assert.match(shopSource, /telegramBotURL/);
assert.match(keystrokeSource, /AutoIt is required for Keystroke Actions/);
assert.match(keystrokeSource, /https:\/\/www\.autoitscript\.com\/site\/autoit\/downloads\//);
assert.match(actionEditorSource, /Repeat by Gift Combo/);
assert.match(actionEditorSource, /repeatGiftCombo: true/);
assert.doesNotMatch(actionEditorSource, /repeatGiftComboDelay/);
assert.doesNotMatch(actionEditorSource, /Add 0\.5 delay/);
assert.match(commandEffectSource, /\{message\}/);
assert.match(commandEffectSource, /Saweria donation message/);
assert.match(commandEffectSource, /\{donator\}/);
assert.match(commandEffectSource, /Saweria donor name/);
assert.match(commandEffectSource, /\{amount\}/);
assert.match(commandEffectSource, /\{currency\}/);
assert.match(commandEffectSource, /\{mediatype\}/);
assert.match(commandEffectSource, /\{mediatitle\}/);
assert.match(commandEffectSource, /\{mediaurl\}/);
assert.match(commandEffectSource, /Saweria MediaShare video URL/);
assert.match(commandEffectSource, /All variables can be used anywhere in a Minecraft command/);
assert.match(appSource, /SetRepeatGiftComboDelay/);
assert.match(appSource, /SetRepeatGiftComboDelay\(activePreset\.id, value\)/);
assert.match(appSource, /<span>Add 0\.5 delay<\/span>/);
assert.match(appSource, /activePreset\?\.repeatGiftComboDelay/);
assert.match(appSource, /if \(!desktopRuntime\) return;/);
assert.doesNotMatch(appSource, /if \(!desktopRuntime \|\| !authState\.authorized\) return;\s*let cancelled = false;\s*const check/);
assert.match(appSource, /<LoginPage[\s\S]*\{updatePrompt\}/);

process.stdout.write('Catalog search, simulator delay, global repeat combo pacing, Saweria message token, AutoIt requirement, Shop Telegram checkout and support, inline Action, and gift refresh assertions passed.\n');
