const elements = Object.fromEntries([...document.querySelectorAll('[id]')].map((element) => [element.id, element]));
const sessionPattern = /^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/i;
const eventHistory = [];
const processedDonationIDs = new Set();
const processedDonationOrder = [];
let socket;
let reconnectTimer;
let toastTimer;
let lastSimulationPayload;

function currentSession() {
  const supplied = new URL(location.href).searchParams.get('session') || '';
  if (sessionPattern.test(supplied)) return supplied.toLowerCase();
  const generated = crypto.randomUUID();
  const url = new URL(location.href);
  url.searchParams.set('session', generated);
  window.history.replaceState(null, '', url);
  return generated;
}

let sessionId = currentSession();
const callbackURL = () => `${location.origin}/hooks/saweria/${sessionId}`;
const webSocketURL = () => `${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}/ws/sessions/${sessionId}`;

function renderConnection(connected, label) {
  elements.connectionStatus.classList.toggle('connected', connected);
  elements.connectionStatus.querySelector('span').textContent = label;
  elements.simulate.disabled = !connected;
}

function connect() {
  clearTimeout(reconnectTimer);
  socket?.close();
  renderConnection(false, 'Connecting to demo relay...');
  socket = new WebSocket(webSocketURL());
  socket.addEventListener('open', () => renderConnection(true, 'Demo relay connected'));
  socket.addEventListener('message', (event) => {
    if (event.data === 'pong') return;
    let message;
    try { message = JSON.parse(event.data); } catch { return; }
    if (message.type === 'saweria.webhook') void processWebhook(message);
  });
  socket.addEventListener('close', () => { renderConnection(false, 'Relay disconnected - retrying...'); reconnectTimer = setTimeout(connect, 1800); });
  socket.addEventListener('error', () => socket.close());
}

function setSession(next) {
  sessionId = next;
  const url = new URL(location.href);
  url.searchParams.set('session', sessionId);
  window.history.replaceState(null, '', url);
  elements.sessionId.value = sessionId;
  elements.callbackUrl.value = callbackURL();
  connect();
}

function notify(message) {
  clearTimeout(toastTimer);
  elements.toast.textContent = message;
  elements.toast.classList.add('show');
  toastTimer = setTimeout(() => elements.toast.classList.remove('show'), 3000);
}

const signatureMessage = (payload) => `${payload.version ?? ''}${payload.id ?? ''}${payload.amount_raw ?? ''}${payload.donator_name ?? ''}${payload.donator_email ?? ''}`;
async function hmacHex(secret, message) {
  const encoder = new TextEncoder();
  const key = await crypto.subtle.importKey('raw', encoder.encode(secret), {name: 'HMAC', hash: 'SHA-256'}, false, ['sign']);
  const digest = await crypto.subtle.sign('HMAC', key, encoder.encode(message));
  return [...new Uint8Array(digest)].map((byte) => byte.toString(16).padStart(2, '0')).join('');
}
function equalHex(left, right) {
  const a = String(left || '').trim().toLowerCase().replace(/^sha256=/, '');
  const b = String(right || '').trim().toLowerCase().replace(/^sha256=/, '');
  if (a.length !== b.length || !a.length) return false;
  let difference = 0;
  for (let index = 0; index < a.length; index += 1) difference |= a.charCodeAt(index) ^ b.charCodeAt(index);
  return difference === 0;
}

function setStage(name, state, detail) {
  const stage = document.querySelector(`[data-stage="${name}"]`);
  stage.classList.toggle('active', state === 'active');
  stage.classList.toggle('failed', state === 'failed');
  stage.querySelector('small').textContent = detail;
}
function resetStages() {
  setStage('received', '', 'Waiting for payload'); setStage('verified', '', 'Waiting for stream key');
  setStage('matched', '', 'No rule evaluated'); setStage('executed', '', 'Mock execution only');
}
const formatAmount = (value) => new Intl.NumberFormat('id-ID').format(Number(value) || 0);
function matchesRule(amount) {
  const condition = elements.condition.value;
  const minimum = Math.max(0, Number(elements.amount.value) || 0);
  const maximum = Math.max(minimum, Number(elements.maximum.value) || minimum);
  if (condition === 'any') return {matches: true, description: 'Any Saweria donation'};
  if (condition === 'exact') return {matches: amount === minimum, description: `Exact Rp${formatAmount(minimum)}`};
  if (condition === 'range') return {matches: amount >= minimum && amount <= maximum, description: `Rp${formatAmount(minimum)} - Rp${formatAmount(maximum)}`};
  return {matches: amount >= minimum, description: `Minimum Rp${formatAmount(minimum)}`};
}

async function processWebhook(message) {
  resetStages();
  setStage('received', 'active', new Date(message.receivedAt).toLocaleTimeString());
  let payload;
  try { payload = JSON.parse(message.rawBody); } catch { failPipeline('Payload is not valid JSON.', null, false); return; }
  const key = elements.streamKey.value;
  if (!key) { failPipeline('Enter the Saweria stream key to verify this callback.', payload, false); return; }
  const expected = await hmacHex(key, signatureMessage(payload));
  if (!equalHex(expected, message.signature)) {
    setStage('verified', 'failed', 'HMAC mismatch');
    failPipeline('Signature mismatch. A real Saweria callback may use a newer signing format.', payload, false);
    return;
  }
  setStage('verified', 'active', 'Community HMAC format accepted');
  const donationID = String(payload.id || '').trim();
  if (!donationID) {
    setStage('matched', 'failed', 'Missing donation ID');
    failPipeline('A verified donation without an ID cannot be safely deduplicated.', payload, false);
    return;
  }
  if (processedDonationIDs.has(donationID)) {
    setStage('matched', 'failed', 'Duplicate callback ignored');
    setStage('executed', '', 'Not executed again');
    elements.result.innerHTML = '<strong>Duplicate callback ignored.</strong><span>This donation ID was already processed in this browser session.</span>';
    addHistory(payload, false, 'Duplicate');
    return;
  }
  rememberDonationID(donationID);
  const amount = Math.max(0, Number(payload.amount_raw) || 0);
  const rule = matchesRule(amount);
  if (!rule.matches) {
    setStage('matched', 'failed', `Not matched: ${rule.description}`);
    failPipeline(`Donation Rp${formatAmount(amount)} did not match the demo rule.`, payload, true);
    return;
  }
  setStage('matched', 'active', rule.description);
  setStage('executed', 'active', elements.actionName.value || 'Unnamed Action');
  elements.result.innerHTML = `<strong>Mock Action executed for ${escapeHTML(payload.donator_name || 'Anonymous')}.</strong><span>Rp${formatAmount(amount)} · ${escapeHTML(payload.message || 'No message')}</span>`;
  addHistory(payload, true, 'Executed');
}

function rememberDonationID(id) {
  processedDonationIDs.add(id);
  processedDonationOrder.push(id);
  if (processedDonationOrder.length <= 100) return;
  processedDonationIDs.delete(processedDonationOrder.shift());
}

function failPipeline(reason, payload, verified) {
  elements.result.innerHTML = `<strong>Event was not executed.</strong><span>${escapeHTML(reason)}</span>`;
  if (payload) addHistory(payload, false, verified ? 'Not matched' : 'Rejected');
}
function addHistory(payload, success, status) {
  eventHistory.unshift({payload, success, status, at: new Date()});
  eventHistory.splice(10);
  elements.eventLog.innerHTML = eventHistory.map((entry) => `<div class="event-row"><time>${entry.at.toLocaleTimeString()}</time><div><strong>${escapeHTML(entry.payload.donator_name || 'Anonymous')} · Rp${formatAmount(entry.payload.amount_raw)}</strong><small>${escapeHTML(entry.payload.message || 'No message')}</small></div><em class="${entry.success ? '' : 'failed'}">${entry.status}</em></div>`).join('');
}
function escapeHTML(value) { const node = document.createElement('span'); node.textContent = String(value ?? ''); return node.innerHTML; }

async function simulate() {
  const key = elements.streamKey.value;
  if (!key) { notify('Enter a stream key before running the signed simulator.'); elements.streamKey.focus(); return; }
  const payload = {version: '2022.01', created_at: new Date().toISOString(), id: crypto.randomUUID(), type: 'donation', amount_raw: Math.max(0, Number(elements.donationAmount.value) || 0), cut: 0, donator_name: elements.donatorName.value.trim() || 'Anonymous', donator_email: 'demo@local.invalid', donator_is_user: false, message: elements.message.value.slice(0, 500)};
  lastSimulationPayload = payload;
  elements.replay.disabled = false;
  await sendSimulation(payload);
}
async function sendSimulation(payload) {
  const key = elements.streamKey.value;
  if (!key) { notify('Enter a stream key before running the signed simulator.'); elements.streamKey.focus(); return; }
  const signature = await hmacHex(key, signatureMessage(payload));
  const response = await fetch(callbackURL(), {method: 'POST', headers: {'Content-Type': 'application/json', 'saweria-callback-signature': signature}, body: JSON.stringify(payload)});
  if (!response.ok) notify(`Simulator failed: HTTP ${response.status}`);
}

elements.condition.addEventListener('change', () => { elements.minimumField.hidden = elements.condition.value === 'any'; elements.maximumField.hidden = elements.condition.value !== 'range'; });
elements.simulate.addEventListener('click', () => void simulate());
elements.replay.addEventListener('click', () => { if (lastSimulationPayload) void sendSimulation(lastSimulationPayload); });
elements.copyCallback.addEventListener('click', async () => { await navigator.clipboard.writeText(callbackURL()); notify('Callback URL copied.'); });
elements.newSession.addEventListener('click', () => setSession(crypto.randomUUID()));
elements.toggleKey.addEventListener('click', () => { const showing = elements.streamKey.type === 'text'; elements.streamKey.type = showing ? 'password' : 'text'; elements.toggleKey.textContent = showing ? 'Show' : 'Hide'; });
addEventListener('beforeunload', () => { clearTimeout(reconnectTimer); socket?.close(); });
elements.sessionId.value = sessionId; elements.callbackUrl.value = callbackURL(); resetStages(); connect();
