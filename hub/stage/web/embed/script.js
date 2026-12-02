(function () {
  var main = document.getElementById("stage");
  var status = document.getElementById("status");
  var log = document.getElementById("utterances");
  var tabs = document.getElementById("artifacts");
  var shown = document.getElementById("artifact");
  var own = null, shared = null, sharedHTML = shown.innerHTML, pulse = null;
  function sharedFocus() { var f = tabs.querySelector(".tab.focused"); return f ? f.getAttribute("data-artifact") : null; }
  function mark() {
    tabs.querySelectorAll(".tab").forEach(function (el) {
      var p = el.getAttribute("data-artifact");
      el.classList.toggle("own", own !== null && p === own);
      el.classList.toggle("pulse", own !== null && p === pulse);
      el.setAttribute("aria-selected", String(own === null ? el.classList.contains("focused") : p === own));
    });
  }
  function follow() { own = null; pulse = null; shown.innerHTML = sharedHTML; mark(); }
  function open(p) {
    if (p === sharedFocus()) { follow(); return; }
    own = p; pulse = null; mark();
    load(p);
  }
  function load(p) {
    var u = new URL(main.getAttribute("data-artifact"), location.href);
    u.searchParams.set("path", p);
    fetch(u, { credentials: "same-origin" })
      .then(function (r) { return r.ok ? r.text() : Promise.reject(r.status); })
      .then(function (html) { if (own === p) { shown.innerHTML = html; } })
      .catch(function () { if (own === p) { shown.innerHTML = '<p class="note">This artifact cannot be shown here.</p>'; } });
  }
  // The tabs are buttons, so the keyboard works without a handler of its own.
  tabs.addEventListener("click", function (e) {
    var el = e.target.closest(".tab");
    if (el) { open(el.getAttribute("data-artifact")); }
  });
  // The tab of the minutes carries a version of the minutes: the own focus on the minutes reloads when it changes.
  function minutesVersion() { var m = tabs.querySelector('.tab[data-artifact="minutes"]'); return m ? m.getAttribute("data-version") : null; }
  var jump = document.getElementById("jump");
  function atEnd() { return log.scrollHeight - log.scrollTop - log.clientHeight < 32; }
  function toEnd() { log.scrollTop = log.scrollHeight; jump.hidden = true; }
  log.addEventListener("scroll", function () { if (atEnd()) { jump.hidden = true; } });
  jump.addEventListener("click", toEnd);
  // A run of spoken sentences opens and closes on a click. The region is replaced on every change,
  // so the page remembers which runs are open and applies that again.
  var openRuns = {};
  function applyRuns() {
    log.querySelectorAll(".run").forEach(function (run) {
      var on = openRuns[run.getAttribute("data-run")] === true;
      run.querySelector(".run-toggle").setAttribute("aria-expanded", String(on));
      run.querySelector(".run-lines").hidden = !on;
    });
  }
  log.addEventListener("click", function (e) {
    var t = e.target.closest(".run-toggle");
    if (!t) { return; }
    var id = t.parentNode.getAttribute("data-run");
    openRuns[id] = openRuns[id] !== true;
    applyRuns();
  });
  toEnd();
  // The message box of a page with an identity. A message keeps its ID until it is sent, so a
  // repeated send after an error has no extra effect.
  var say = document.getElementById("say");
  if (say) {
    var field = document.getElementById("say-text");
    var sayError = document.getElementById("say-error");
    var button = say.querySelector("button");
    var pending = null;
    var newID = function () {
      if (window.crypto && crypto.randomUUID) { return crypto.randomUUID(); }
      return "m-" + Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 12);
    };
    var send = function () {
      var text = field.value.trim();
      if (!text || button.disabled) { return; }
      if (pending === null || pending.text !== text) { pending = { text: text, id: newID() }; }
      button.disabled = true;
      fetch(say.getAttribute("data-say"), {
        method: "POST", credentials: "same-origin",
        body: new URLSearchParams({ text: text, id: pending.id, csrf: say.getAttribute("data-csrf") })
      }).then(function (r) {
        if (r.ok) { return null; }
        return r.text().then(function (t) { throw new Error(t || "Not sent (" + r.status + ")."); });
      }).then(function () {
        pending = null; field.value = ""; sayError.hidden = true; sayError.textContent = "";
      }).catch(function (e) {
        sayError.textContent = e && e.message && e.name !== "TypeError" ? e.message : "Not sent. Check the connection and send again.";
        sayError.hidden = false;
      }).then(function () { button.disabled = false; field.focus(); });
    };
    say.addEventListener("submit", function (e) { e.preventDefault(); send(); });
    // Enter sends, Shift+Enter makes a new line.
    field.addEventListener("keydown", function (e) {
      if (e.key === "Enter" && !e.shiftKey && !e.isComposing) { e.preventDefault(); send(); }
    });
  }
  // A guest gets the command that joins with the client: one line to copy, new on request.
  var client = document.getElementById("client");
  if (client) {
    var command = document.getElementById("client-command");
    var clientError = document.getElementById("client-error");
    var fresh = document.getElementById("client-new");
    var copy = document.getElementById("client-copy");
    var agent = document.getElementById("client-agent");
    var agentPrompt = document.getElementById("client-prompt");
    var select = function (el) {
      if (navigator.clipboard) { navigator.clipboard.writeText(el.textContent); }
      var range = document.createRange(); range.selectNodeContents(el);
      var sel = window.getSelection(); sel.removeAllRanges(); sel.addRange(range);
    };
    // One answer fills both blocks: the command, and the prompt for an agent with the same command.
    fresh.addEventListener("click", function () {
      fresh.disabled = true;
      fetch(client.getAttribute("data-client"), { method: "POST", credentials: "same-origin", headers: { "X-Office-Stage": "1" } })
        .then(function (r) {
          if (r.ok) { return r.json(); }
          return r.text().then(function (t) { throw new Error(t || "No command (" + r.status + ")."); });
        })
        .then(function (v) {
          command.textContent = v.command; command.hidden = false; copy.hidden = false;
          agentPrompt.textContent = v.prompt; agent.hidden = false;
          clientError.hidden = true; fresh.textContent = "New command";
        })
        .catch(function (e) {
          clientError.textContent = e && e.message && e.name !== "TypeError" && e.name !== "SyntaxError" ? e.message : "No command. Check the connection and try again.";
          clientError.hidden = false;
        })
        .then(function () { fresh.disabled = false; });
    });
    copy.addEventListener("click", function () { select(command); });
    document.getElementById("client-prompt-copy").addEventListener("click", function () { select(agentPrompt); });
  }
  var es = new EventSource(main.getAttribute("data-events"));
  ["status", "origin", "participants", "artifactlog", "needs", "bots"].forEach(function (name) {
    es.addEventListener(name, function (e) { document.getElementById(name).innerHTML = e.data; });
  });
  es.addEventListener("artifacts", function (e) {
    var before = minutesVersion();
    tabs.innerHTML = e.data;
    var now = sharedFocus();
    if (own !== null && now !== shared) { pulse = now; }
    if (own !== null && own === now) { follow(); }
    shared = now;
    mark();
    if (own === "minutes" && minutesVersion() !== before) { load(own); }
  });
  es.addEventListener("artifactlog", function () { if (own !== null) { load(own); } });
  es.addEventListener("artifact", function (e) {
    sharedHTML = e.data;
    if (own === null) { shown.innerHTML = e.data; }
  });
  es.addEventListener("utterances", function (e) {
    var stay = atEnd(), top = log.scrollTop;
    log.innerHTML = e.data;
    applyRuns();
    if (stay) { toEnd(); } else { log.scrollTop = top; jump.hidden = false; }
  });
  es.addEventListener("end", function () { es.close(); });
  es.onerror = function () {
    status.textContent = es.readyState === EventSource.CLOSED ? "Not connected. Reload the page." : "Reconnecting …";
  };
})();