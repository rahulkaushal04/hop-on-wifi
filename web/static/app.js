// Hop-on's screens: plain JavaScript, no build step.
//
// How it works: the server owns all state. Every action returns the new state, which is kept
// in serverState, and render() draws the page from it. Changes made elsewhere arrive through
// an event stream that says "read the state again".
//
// The content security policy forbids inline scripts and styles, and pass names are only ever
// written with textContent.

const byId = id => document.getElementById(id);

const timeLimitChoices = [[30,"30 min"],[60,"1 hour"],[180,"3 hours"],[360,"6 hours"],[1440,"24 hours"],["custom","Custom"],[0,"Until I revoke"]];
const routerBusyMessage = "Your router is applying this. It can take up to a minute.";
const offlineMessage = "Hop-on is not answering. Check that it is still running, then reload this page.";
const refusedMessage = "Hop-on refused this page. The computer's address may have changed: open the one shown in Settings on the computer.";
const screenIds = ["loading","sign-in","pin-entry","pass-list","new-pass","pass-detail","settings"];
const sideBySideQuery = matchMedia("(min-width:46rem) and (min-height:30rem)"); // must match app.css
const reducedMotionQuery = matchMedia("(prefers-reduced-motion:reduce)");
const finePointerQuery = matchMedia("(pointer:fine)");

let serverState = {};
let requestedScreen = "pass-list"; // where the person asked to be
let currentScreen = "loading";     // what render() decided to show
let selectedSlot = 0;              // the pass shown on the card
let isBusy = false;                // a router action is running
let loadedCodeKey = "";            // which pass the QR tile was last loaded for
let cardKey = "";                  // that pass's password, shown only when asked for
let eventStream;
let latestRequestId = 0;           // lets a late reply be ignored
let hasMissedUpdate = false;
let isServerUnreachable = false;

function createElement(tag, text, properties) {
  const node = Object.assign(document.createElement(tag), properties);
  if (text) node.textContent = text;
  return node;
}

/* ---- Pass status and labels ---- */

const allPasses = () => serverState.passes || [];
const confirmedPasses = () => allPasses().filter(pass => !pass.pending); // the ones with a code to show
const isOverdue = pass => !!pass.ends && new Date(pass.ends) <= Date.now();
const expiringMinutes = 10;
const isExpiring = pass => !pass.pending && !!pass.ends && !isOverdue(pass) && new Date(pass.ends) - Date.now() <= expiringMinutes * 60000;

function timeLeftText(pass) {
  if (pass.pending && !isOverdue(pass)) return "Not confirmed yet";
  if (!pass.ends) return "Until you revoke";
  if (isOverdue(pass)) return "Time is up";
  const minutes = Math.ceil((new Date(pass.ends) - Date.now()) / 60000);
  if (minutes >= 1440) {
    const days = Math.floor(minutes / 1440), hours = Math.floor(minutes % 1440 / 60);
    return [`${days} ${days === 1 ? "day" : "days"}`, hours && `${hours} h`].filter(Boolean).join(" ");
  }
  return [minutes >= 60 && `${Math.floor(minutes / 60)} h`, minutes % 60 && `${minutes % 60} min`].filter(Boolean).join(" ");
}

function clockText(when) {
  const date = new Date(when);
  const time = date.toLocaleTimeString([], {hour:"numeric", minute:"2-digit"});
  const today = new Date(), tomorrow = new Date(today);
  tomorrow.setDate(today.getDate() + 1);
  if (date.toDateString() === today.toDateString()) return time;
  if (date.toDateString() === tomorrow.toDateString()) return `${time} tomorrow`;
  return `${time} ${date.toLocaleDateString([], {weekday:"short", day:"numeric", month:"short"})}`;
}

// What happens next to an overdue pass. Nothing has ended until the router says so.
const overdueNote = () => serverState.signedIn
  ? "Waiting for the router to switch it off."
  : "Sign in on the computer to remove it.";

/* ---- Small interactions ---- */

// A second tap confirms, so nobody is cut off by accident.
function requireSecondTap(button, confirmLabel, action) {
  let timer, armedAt;
  button.disarm = () => {
    if (!button.classList.contains("awaiting-confirm")) return;
    clearTimeout(timer);
    button.classList.remove("awaiting-confirm");
    button.textContent = button.dataset.label;
  };
  button.onclick = () => {
    if (!button.classList.contains("awaiting-confirm")) {
      button.dataset.label = button.textContent;
      button.classList.add("awaiting-confirm");
      button.textContent = confirmLabel();
      announce(`${button.textContent} Press again to confirm.`);
      armedAt = Date.now();
      timer = setTimeout(button.disarm, 8000);
      return;
    }
    if (Date.now() - armedAt < 400) return; // the second half of a double tap
    button.disarm();
    action();
  };
}

// The card grows out of the row it came from, and goes back the same way.
// It only moves things visually, so it never blocks a tap.
function animateFromRect(node, from) {
  const to = node.getBoundingClientRect();
  if (!from || !to.width) return;
  node.getAnimations().forEach(animation => animation.cancel());
  if ("keyboard" in document.body.dataset) return;
  if (reducedMotionQuery.matches) return node.animate([{opacity:0}, {opacity:1}], 200);
  const x = from.x + from.width / 2 - to.x - to.width / 2;
  const y = from.y + from.height / 2 - to.y - to.height / 2;
  node.animate([{transform:`translate(${x}px,${y}px) scale(.9)`, opacity:.3}, {transform:"none", opacity:1}],
    {duration:240, easing:"cubic-bezier(.32,.72,0,1)"});
}

/* ---- Moving between screens ---- */

const findRow = slot => byId("pass-items").querySelector(`[data-slot="${slot}"]`);

function showPass(slot) {
  const from = findRow(slot)?.getBoundingClientRect();
  selectedSlot = slot;
  loadedCodeKey = ""; // ask again, even for the pass already on screen
  navigateTo("pass-detail");
  animateFromRect(byId("pass-card"), from);
}

function goBack() {
  const from = currentScreen === "pass-detail" && byId("pass-card").getBoundingClientRect();
  navigateTo("pass-list");
  const row = findRow(selectedSlot);
  if (from && row && !sideBySideQuery.matches) animateFromRect(row, from);
}

function navigateTo(screenId) {
  requestedScreen = screenId;
  byId("error-banner").hidden = true;
  render();
}

/* ---- Drawing ---- */

// Reading a code does not touch the router, so it never blocks the screen.
async function loadQrCode(pass) {
  const key = `${pass.slot}|${pass.ssid}|${pass.ends || ""}`;
  if (loadedCodeKey === key) return;
  loadedCodeKey = key;
  const tile = byId("qr-tile");
  // A re-check of the same pass keeps its code on screen.
  if (tile.dataset.key !== key) {
    tile.textContent = "Making the code…";
    hideKey(); // never show one pass's password on another's card
    cardKey = "";
  }
  tile.dataset.key = key;
  let reply;
  try { reply = await postJson("/api/qr", {slot: pass.slot}); } catch { reply = {error: offlineMessage}; }
  if (loadedCodeKey !== key) return; // another pass was chosen meanwhile
  if (reply.qr) {
    cardKey = reply.key || "";
    if (!byId("card-key").hidden) byId("card-key").textContent = cardKey;
    // An unchanged code is left alone, so it does not blink while a phone is scanning it.
    if (tile.querySelector("img")?.src !== reply.qr) {
      tile.replaceChildren(createElement("img", "", {src: reply.qr, alt: `QR code that joins ${pass.ssid}`}));
    }
    return;
  }
  tile.textContent = "No code to show. Choose the pass again.";
  if (reply.authed === false) { serverState = reply; render(); }
  if (reply.error) showError(reply.error);
}

function createPassRow(pass) {
  // The whole row opens the pass. Revoking is on the pass's card only.
  const open = createElement("button", "", {className: "pass-summary-button"});
  open.append(createElement("span", pass.name, {className: "pass-name"}),
    createElement("span", "", {className: "pass-time"}), createElement("span", "", {className: "pass-end"}));
  open.onclick = () => showPass(pass.slot);
  const row = createElement("li", "", {className: "pass-row"});
  row.dataset.slot = pass.slot;
  row.append(open);
  return row;
}

function renderPassList() {
  const list = byId("pass-items");
  // Rows are only rebuilt when the passes change, so focus and a half-confirmed revoke survive the clock.
  const key = JSON.stringify(allPasses().map(pass => [pass.slot, pass.name, pass.ssid, pass.ends, pass.pending]));
  if (list.dataset.key !== key) {
    list.dataset.key = key;
    list.replaceChildren(...allPasses().map(createPassRow));
    if (!allPasses().length) {
      const emptyState = createElement("li", "", {className: "empty-state"});
      emptyState.append(createElement("h2", "No passes yet"), createElement("p", "Create a temporary Wi-Fi and share it by QR code. Your own password stays private."));
      list.append(emptyState);
    }
  }
  for (const pass of allPasses()) {
    const row = findRow(pass.slot);
    // Signed out, Hop-on cannot end a pass, so it shows no countdown it cannot keep.
    const unwatched = !serverState.signedIn;
    row.classList.toggle("unwatched", unwatched);
    row.classList.toggle("overdue", isOverdue(pass));
    row.classList.toggle("pending", !!pass.pending);
    row.classList.toggle("expiring", !unwatched && isExpiring(pass));
    row.setAttribute("aria-current", String(currentScreen === "pass-detail" && pass.slot === selectedSlot));
    row.querySelector(".pass-time").textContent = unwatched && !isOverdue(pass) ? "Not being watched"
      : pass.ends && !pass.pending && !isOverdue(pass) ? `${timeLeftText(pass)} left` : timeLeftText(pass);
    row.querySelector(".pass-end").textContent = isOverdue(pass) ? overdueNote()
      : pass.pending ? (unwatched ? "Sign in on the computer to check it." : "Waiting for the router. Check again, or revoke it.")
      : !pass.ends ? ""
      : unwatched ? `Due to end ${clockText(pass.ends)}. Sign in on the computer so Hop-on can end it.`
      : `Ends ${clockText(pass.ends)}`;
    row.querySelector("button").disabled = unwatched;
  }
}

function renderPassCard() {
  const pass = allPasses().find(pass => pass.slot === selectedSlot);
  if (byId("card-name").textContent !== pass.name) byId("card-revoke").disarm();
  byId("card-name").textContent = pass.name;
  byId("pass-card").classList.toggle("expiring", isExpiring(pass));
  byId("pass-card").classList.toggle("overdue", isOverdue(pass));
  byId("card-ssid").textContent = pass.ssid;
  byId("card-time-label").textContent = pass.ends && !isOverdue(pass) ? "Time left" : "Time";
  byId("card-time").textContent = timeLeftText(pass);
  byId("card-note").textContent = isOverdue(pass) ? `Time is up. ${overdueNote()}`
    : pass.ends ? `Ends at ${clockText(pass.ends)}. Keep Hop-on running so it can switch the network off.`
      + (pass.ssid.endsWith(" 5G") ? " The router has no backup timer on 5 GHz." : "")
    : "Stays on until you revoke it.";
  byId("card-revoke").disabled = isBusy;
  byId("card-extend").disabled = isBusy;
  byId("card-extend").hidden = pass.pending || !pass.ends;
  byId("show-key").hidden = byId("card-hint").hidden = !!pass.pending;
  if (pass.pending) {
    loadedCodeKey = "";
    hideKey();
    delete byId("qr-tile").dataset.key;
    byId("qr-tile").textContent = "No code until the router confirms this pass.";
    byId("card-note").textContent = "The router has not confirmed this pass. Check again, or revoke it.";
    return;
  }
  loadQrCode(pass);
}

function hideKey() {
  byId("card-key").hidden = byId("copy-key").hidden = true;
  byId("card-key").textContent = "";
  byId("show-key").textContent = "Show password";
  byId("show-key").setAttribute("aria-expanded", "false");
}

function clearPassCard() {
  loadedCodeKey = cardKey = "";
  hideKey();
  byId("qr-tile").replaceChildren();
  delete byId("qr-tile").dataset.key;
  byId("card-revoke").disarm();
}

function renderSettings() {
  byId("computer-settings").hidden = !serverState.local;
  byId("phone-help").textContent = !serverState.phoneURL
    ? "This computer has no home-network address, so phones cannot reach it."
    : serverState.pinSet ? `On your phone, open ${serverState.phoneURL} and enter your PIN.`
    : `Set a PIN, then open ${serverState.phoneURL} on your phone.`;
  byId("set-pin-form").hidden = !serverState.phoneURL;
  const address = serverState.pinSet ? serverState.phoneURL || "" : "";
  byId("phone-qr").hidden = !address;
  byId("copy-phone-url").hidden = !serverState.phoneURL || !navigator.clipboard;
  if (address && byId("phone-qr").dataset.address !== address) {
    byId("phone-qr").dataset.address = address;
    postJson("/api/qr", {slot: 0}).then(reply => {
      if (reply.qr) byId("phone-qr").replaceChildren(createElement("img", "", {src: reply.qr, alt: "QR code that opens Hop-on on a phone"}));
    }).catch(() => delete byId("phone-qr").dataset.address);
  }
  byId("set-pin-label").textContent = serverState.pinSet ? "New 6-digit PIN" : "Choose a 6-digit PIN";
  byId("set-pin-button").textContent = serverState.pinSet ? "Change PIN and sign phones out" : "Turn on phone access";
  byId("sign-out-button").textContent = serverState.local ? "Sign out of the router" : "Sign out on this phone";
  byId("sign-out-button").hidden = serverState.local && !serverState.signedIn;
}

// Decides which screen applies, then fills it in. Safe to call at any time.
function render() {
  let next = requestedScreen;
  if (!serverState.authed) next = "pin-entry";
  else if (serverState.local && !serverState.signedIn && requestedScreen !== "settings") next = "sign-in";
  // "App" screens have the pass list beside them on wide screens; sign-in and PIN stand alone.
  const isAppScreen = !["loading","sign-in","pin-entry"].includes(next) && !(serverState.local && !serverState.signedIn);
  const isSideBySide = isAppScreen && sideBySideQuery.matches;

  if (next === "pass-detail" && !(serverState.signedIn && allPasses().some(pass => pass.slot === selectedSlot))) {
    next = requestedScreen = "pass-list";
  }
  // Side by side there is room for a pass, so one is always picked.
  if (isSideBySide && next === "pass-list" && serverState.signedIn && allPasses().length) {
    next = "pass-detail"; // requestedScreen is left alone, so a narrowed window goes back to the list
    if (!allPasses().some(pass => pass.slot === selectedSlot)) selectedSlot = (confirmedPasses()[0] || allPasses()[0]).slot;
  }

  const previous = currentScreen;
  currentScreen = next;
  for (const id of screenIds) byId(id).hidden = id !== currentScreen;
  if (isSideBySide) byId("pass-list").hidden = false;
  byId("no-selection").hidden = !(isSideBySide && currentScreen === "pass-list");
  byId("no-selection-text").textContent = serverState.signedIn ? "A pass's QR code appears here." : "Sign in to the router on the computer to see codes.";
  document.body.classList.toggle("split", isAppScreen);

  const others = serverState.others || 0; // switched on by the owner, so not Hop-on's to use
  const free = serverState.max - others;
  const allInUse = serverState.signedIn && allPasses().length >= free;
  const othersText = others === 1 ? "1 network that was already on is left alone."
    : others ? `${others} networks that were already on are left alone.` : "";
  byId("pass-summary").textContent = !serverState.signedIn
    ? "Hop-on was restarted or signed out. Sign in to the router on the computer to manage passes."
    : [allPasses().length ? `${allPasses().length} of ${free} in use.` : "",
       othersText,
       serverState.checkedAt ? `Checked ${clockText(serverState.checkedAt)}` : ""].filter(Boolean).join(" ");
  renderPassList();
  byId("refresh-button").hidden = !serverState.signedIn;
  byId("refresh-button").disabled = isBusy;
  byId("all-in-use-note").hidden = !allInUse;
  byId("all-in-use-note").textContent = !others
    ? `All ${serverState.max} spare networks are in use. Revoke a pass to make a new one.`
    : allPasses().length ? "No spare network is free. Revoke a pass, or switch one of yours off on the router."
    : "No spare network is free. Switch one off on the router to make a pass.";
  byId("new-pass-button").disabled = isBusy || allInUse || !serverState.signedIn;
  byId("band").hidden = !serverState.has5GHz;

  if (currentScreen === "pass-detail") renderPassCard();
  else clearPassCard();
  if (currentScreen === "settings") renderSettings();

  const heading = byId(currentScreen).querySelector("h1")?.textContent;
  document.title = heading && currentScreen !== "loading" ? `${heading} · Hop-on` : "Hop-on";

  // Move focus to the new screen's heading. Picking another pass side by side keeps focus where it is.
  const isBeside = screenId => isSideBySide && (screenId === "pass-list" || screenId === "pass-detail");
  if (previous !== currentScreen && currentScreen !== "loading" && !(isBeside(previous) && isBeside(currentScreen))) {
    // With a mouse and keyboard, start in the field to be filled in.
    const field = ["sign-in","pin-entry"].includes(currentScreen) && finePointerQuery.matches && byId(currentScreen).querySelector("input");
    (field || byId(isBeside(currentScreen) ? "pass-list" : currentScreen).querySelector("h1")).focus({preventScroll: true});
  }
  // Here, not in navigateTo(): another screen signing out can bring us to sign-in too.
  if (previous !== currentScreen && currentScreen === "sign-in") queueMicrotask(detectRouter);
}

/* ---- Talking to Hop-on ---- */

// Read out by screen readers. Cleared first, so the same words are heard again.
function announce(text) {
  byId("announce").textContent = "";
  setTimeout(() => { byId("announce").textContent = text; }, 50);
}

function showError(text) {
  announce(text);
  byId("error-text").textContent = text;
  byId("error-banner").hidden = false;
}

function setBusy(message) {
  isBusy = !!message;
  byId("busy-banner").hidden = !isBusy;
  byId("busy-text").textContent = message || "";
  if (message) announce(message);
  for (const button of document.querySelectorAll("button[data-uses-router]")) button.disabled = isBusy;
}

async function postJson(path, body) {
  // X-Hop-On proves the request comes from this page; see web/server.go.
  const response = await fetch(path, {method:"POST", headers:{"Content-Type":"application/json","X-Hop-On":"1"}, body:JSON.stringify(body || {})});
  return readReply(response);
}

function readReply(response) {
  if (response.status === 403) throw new Error(refusedMessage); // not JSON
  return response.json();
}

const problemText = error => error?.message === refusedMessage ? refusedMessage : offlineMessage;

async function fetchState() {
  return readReply(await fetch("/api/state"));
}

// Runs one action at a time, with a busy message, and redraws. Returns whether it worked.
async function runAction(path, body, busyMessage) {
  if (isBusy) return false;
  latestRequestId++; // a read already on its way is now out of date
  byId("error-banner").hidden = true;
  setBusy(busyMessage);
  let problem = "";
  try {
    serverState = await postJson(path, body);
    problem = serverState.error || "";
  } catch (error) {
    problem = problemText(error);
  }
  setBusy("");
  render();
  if (problem) showError(problem);
  if (hasMissedUpdate) { hasMissedUpdate = false; refreshState(); }
  return !problem;
}

// Asks Hop-on, never the router, for the latest.
async function refreshState() {
  if (currentScreen === "loading") return;
  if (isBusy) { hasMissedUpdate = true; return; } // looked at again when this screen's own action ends
  const requestId = ++latestRequestId;
  try {
    const latest = await fetchState();
    if (requestId !== latestRequestId || isBusy) return; // something newer is on its way
    serverState = latest;
    if (isServerUnreachable && byId("error-text").textContent === offlineMessage) byId("error-banner").hidden = true;
    isServerUnreachable = false;
    loadedCodeKey = ""; // another device may have replaced the pass in this slot
    render();
    openEventStream();
  } catch (error) {
    if (!isServerUnreachable) showError(problemText(error)); // said once, not on every retry
    isServerUnreachable = true;
  }
}

// Hop-on says when something changes. The connection is dropped while the page is out of
// sight, because a browser only allows a few to the same address.
function openEventStream() {
  if (!serverState.authed || document.hidden) return;
  if (eventStream && eventStream.readyState !== EventSource.CLOSED) return;
  eventStream = new EventSource("/api/events");
  eventStream.onopen = eventStream.onmessage = refreshState; // on open too, to catch what was missed
  // Either Hop-on stopped, or it refused us, usually a signed-out phone. Reading the state says which.
  eventStream.onerror = () => setTimeout(refreshState, 2000);
}

async function detectRouter() {
  if (isBusy) return; // runAction would skip it, and that is not "not found"
  byId("detect-retry").hidden = true;
  byId("router-model").textContent = "Looking for your router…";
  const found = await runAction("/api/detect", {}, "Looking for your router…");
  byId("router-model").textContent = found ? `${serverState.model} found` : "No supported router found yet";
  byId("detect-retry").hidden = found;
}

const revokePass = slot => runAction("/api/remove", {slot}, routerBusyMessage).then(ok => {
  if (!ok) return;
  navigateTo("pass-list");
  // The revoked button is gone; do not leave a keyboard user at the top of the document.
  if (document.activeElement === document.body) byId("pass-list").querySelector("h1").focus({preventScroll: true});
});

async function startApp() {
  try { serverState = await fetchState(); } catch {
    byId("loading").querySelector("h1").textContent = "Cannot open Hop-on";
    byId("retry-button").hidden = false;
    return showError(offlineMessage);
  }
  navigateTo("pass-list");
  openEventStream();
  // One fresh look at the router when the page opens.
  if (serverState.authed && serverState.signedIn) runAction("/api/refresh", {}, "Reading your router…");
}

/* ---- Wiring ---- */

function onFormSubmit(id, handler) {
  byId(id).onsubmit = async event => {
    event.preventDefault();
    await handler(new FormData(event.target), event.target);
  };
}

onFormSubmit("sign-in-form", async (fields, form) => {
  if (await runAction("/api/login", {user: fields.get("user"), password: fields.get("password")}, "Signing in to your router…")) navigateTo("pass-list");
  form.password.value = "";
});
onFormSubmit("pin-form", async (fields, form) => {
  if (await runAction("/api/pin-login", {pin: fields.get("pin")}, "Checking your PIN…")) startApp();
  form.reset();
});
onFormSubmit("new-pass-form", async (fields, form) => {
  const custom = fields.get("minutes") === "custom";
  const minutes = custom ? Number(fields.get("hours")) * 60 + Number(fields.get("extraMinutes")) : Number(fields.get("minutes"));
  // 0 means "until I revoke", so an empty custom time must not get through.
  if (custom && minutes < 5) return showError("Choose a time from 5 minutes to 7 days.");
  if (await runAction("/api/create", {name: fields.get("name"), minutes, fiveGHz: serverState.has5GHz && fields.get("band") === "5"}, routerBusyMessage)) {
    form.reset();
    showPass(serverState.created);
  }
});
onFormSubmit("set-pin-form", async (fields, form) => {
  if (await runAction("/api/pin", {pin: fields.get("pin")}, "Saving your PIN…")) form.reset();
});

// The server accepts 5 minutes to 7 days; see passes.go.
byId("time-limit-chips").append(...timeLimitChoices.map(([minutes, label]) => {
  const input = createElement("input", "", {type: "radio", name: "minutes", value: minutes, defaultChecked: minutes === 180});
  const chip = createElement("label");
  chip.append(input, createElement("span", label));
  return chip;
}));

// The custom fields are only shown, and only checked by the browser, while "Custom" is chosen.
function showCustomTime() {
  const box = byId("custom-time");
  box.hidden = box.disabled = byId("new-pass-form").elements.minutes.value !== "custom";
}
byId("time-limit-chips").onchange = showCustomTime;
byId("new-pass-form").onreset = () => setTimeout(showCustomTime); // after the radios have reset

byId("detect-retry").onclick = detectRouter;
byId("card-extend").onclick = () => runAction("/api/extend", {slot: selectedSlot, minutes: 60}, routerBusyMessage);
byId("show-key").onclick = () => {
  if (!byId("card-key").hidden) return hideKey();
  if (!cardKey) return;
  byId("card-key").textContent = cardKey;
  byId("card-key").hidden = false;
  byId("copy-key").hidden = !navigator.clipboard; // not offered over plain HTTP
  byId("show-key").textContent = "Hide password";
  byId("show-key").setAttribute("aria-expanded", "true");
};
const copy = (text, done) => navigator.clipboard.writeText(text).then(() => announce(done), () => showError("Could not copy. Select the text instead."));
byId("copy-key").onclick = () => copy(cardKey, "Password copied");
byId("copy-phone-url").onclick = () => copy(serverState.phoneURL, "Address copied");
byId("new-pass-button").onclick = () => navigateTo("new-pass");
byId("settings-button").onclick = byId("sign-in-settings-button").onclick = () => navigateTo("settings");
for (const button of document.querySelectorAll("[data-go-back]")) button.onclick = goBack;
requireSecondTap(byId("card-revoke"), () => `Revoke ${byId("card-name").textContent}?`, () => revokePass(selectedSlot));
byId("refresh-button").onclick = () => runAction("/api/refresh", {}, "Reading your router…");
byId("sign-out-button").onclick = async () => {
  if (await runAction(serverState.local ? "/api/logout" : "/api/pin-logout", {}, "Signing out…")) navigateTo("pass-list");
};
byId("error-dismiss").onclick = () => { byId("error-banner").hidden = true; };
byId("retry-button").onclick = () => location.reload();

// Keyboard actions are repeated often, so they do not animate.
document.addEventListener("pointerdown", () => delete document.body.dataset.keyboard, true);
document.addEventListener("keydown", event => {
  document.body.dataset.keyboard = "";
  if (event.metaKey || event.ctrlKey || event.altKey || event.target.matches("input")) return;
  if (event.key === "Escape" && ["new-pass","settings","pass-detail"].includes(currentScreen)) return goBack();
  // Letter and arrow keys only act while the pass list has focus.
  if (!byId("pass-list").contains(event.target)) return;
  if (event.key.toLowerCase() === "n" && !byId("new-pass-button").disabled) { event.preventDefault(); navigateTo("new-pass"); }
  const step = {ArrowDown: 1, ArrowUp: -1}[event.key];
  if (step && sideBySideQuery.matches && currentScreen === "pass-detail") {
    event.preventDefault();
    const passes = allPasses();
    const index = passes.findIndex(pass => pass.slot === selectedSlot);
    const next = passes[(index + step + passes.length) % passes.length];
    showPass(next.slot);
    findRow(next.slot).querySelector(".pass-summary-button").focus();
  }
});
document.addEventListener("touchstart", () => {}, {passive: true}); // lets iOS show :active on press
document.addEventListener("visibilitychange", () => {
  if (!document.hidden) return refreshState();
  eventStream?.close();
});
sideBySideQuery.onchange = () => { if (currentScreen !== "loading") render(); };
setInterval(refreshState, 30000); // moves the clock on, and covers a lost connection

startApp();
