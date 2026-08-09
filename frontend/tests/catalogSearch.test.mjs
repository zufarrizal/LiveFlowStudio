import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {searchCatalogItems} from '../src/lib/catalogSearch.ts';
import {matchesSaweriaEventRule, suggestedSaweriaTestAmount} from '../src/domain/saweriaRule.ts';
import {telegramBotURL, telegramProductURL} from '../src/lib/telegramLinks.ts';
import {publicErrorMessage, redactDiagnosticText, redactSensitiveText} from '../src/lib/publicErrors.ts';
import {activeActionEffects} from '../src/types.ts';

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

assert.deepEqual(activeActionEffects({effects: ['picture', 'audio', 'video'], disabledEffects: ['picture', 'video']}), ['audio']);
assert.deepEqual(activeActionEffects({effects: ['audio'], disabledEffects: []}), ['audio']);

const appShellSource = readFileSync(new URL('../src/components/AppShell.tsx', import.meta.url), 'utf8');
const appSource = readFileSync(new URL('../src/App.tsx', import.meta.url), 'utf8');
const setupSource = readFileSync(new URL('../src/pages/SetupPage.tsx', import.meta.url), 'utf8');
const adminAppSource = readFileSync(new URL('../../admin-app/frontend/src/App.tsx', import.meta.url), 'utf8');
const shopSource = readFileSync(new URL('../src/pages/ShopPage.tsx', import.meta.url), 'utf8');
const keystrokeSource = readFileSync(new URL('../src/components/action-effects/KeystrokeEffectConfig.tsx', import.meta.url), 'utf8');
assert.match(appShellSource, /Refresh gifts/);
assert.match(appSource, /onConfigurationImported=\{tiktokCatalog\.refresh\}/);
assert.match(appSource, /MANUAL_TEST_DELAY_SECONDS = 5/);
assert.match(appSource, /trigger === 'gift-specific'/);
assert.match(appSource, /simulationCountdown\.seconds/);
assert.match(setupSource, /onConfigurationImported\(\)/);
assert.match(setupSource, /Remove saved key/);
assert.match(setupSource, /Saved securely/);
assert.doesNotMatch(adminAppSource, /Live@3Flow|defaultUserPassword/);
assert.match(adminAppSource, /Set a unique replacement password/);
assert.match(shopSource, /Store Support/);
assert.match(shopSource, /telegramBotURL/);
assert.match(keystrokeSource, /AutoIt is required for Keystroke Actions/);
assert.match(keystrokeSource, /https:\/\/www\.autoitscript\.com\/site\/autoit\/downloads\//);

process.stdout.write('Catalog search, simulator delay, AutoIt requirement, Shop Telegram checkout and support, inline Action, and gift refresh assertions passed.\n');
