(function () {
  var box = document.getElementById("waiting");
  var state = document.getElementById("state");
  var texts = {
    "waiting": "You are in the waiting room. A member of the meeting sees your name and lets you in.",
    "admitted": "You are in. Opening the meeting …",
    "sent-away": "A member of the meeting did not let you in.",
    "removed": "A member of the meeting removed you from the meeting.",
    "ended": "The meeting has ended.",
    "refused": "This invitation does not work any more. Ask a member of the meeting for a new one."
  };
  var prompt = document.getElementById("agent-prompt");
  document.getElementById("agent-copy").addEventListener("click", function () {
    if (navigator.clipboard) { navigator.clipboard.writeText(prompt.textContent); }
    var range = document.createRange(); range.selectNodeContents(prompt);
    var sel = window.getSelection(); sel.removeAllRanges(); sel.addRange(range);
  });
  var es = new EventSource(box.getAttribute("data-wait"));
  es.addEventListener("state", function (e) {
    state.setAttribute("data-state", e.data);
    state.textContent = texts[e.data] || e.data;
    if (e.data === "admitted") { es.close(); location.replace(box.getAttribute("data-enter")); }
    if (e.data !== "waiting") { es.close(); }
  });
  es.onerror = function () {
    if (es.readyState !== EventSource.CLOSED) { state.textContent = "Reconnecting …"; }
  };
})();
