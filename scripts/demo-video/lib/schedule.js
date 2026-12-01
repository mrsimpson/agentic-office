// The clock of a take. A screenplay lists its beats in order and gives no times: this file sets
// them, so that the film has no dead air and no two voices speak at once.
//
// There are two lanes. Speech (the narrator and the humans) plays one sentence after the other.
// Actions (commands, keys, the browser) run one after the other too, next to the speech:
//   - an action after a sentence of the narrator starts with that sentence;
//   - an action after a sentence of a human starts when the human has finished;
//   - a scene starts when both lanes are done.
// A beat can change this:
//   gap: seconds       the pause before the beat, in place of the usual one
//   after: 'speech'    an action that waits until the sentence before it has ended
//   after: 'actions'   a sentence that waits until the actions before it are done
//   hold: seconds      time to look at the result of an action
// A click can scroll the new page (scroll: pixels from the top), to show the part that matters.
'use strict';

const CPS = 46; // typed characters per second (shoot.js types at this speed)

// How long an action takes, in seconds: a guess that the shoot checks ("started late").
function lengthOf(b) {
  const typing = text => text.length / CPS + 0.35;
  if (b.type) return typing(b.type) + (b.run === false ? 0 : 1.0);
  if (b.shell) return typing(b.cmd) + (b.live ? 2.6 : 1.0) + 0.3;
  if (b.key) return b.confirm ? 1.5 : 0.4;
  if (b.answer) return 0.6;
  if (b.browse) return 1.5;
  if (b.click) return b.scroll ? 3.0 : 1.3;
  if (b.fill) return b.text.length / 16 + 0.8;
  if (b.arrive) return 1.5;
  if (b.run) return 0.5;
  if (b.join) return 1.0;
  return 0;
}

// Sets b.at for every beat of the take. seconds(role, text) is the length of a sentence.
function schedule(take, seconds) {
  let speechStart = 0;
  let speechEnd = 0;
  let speaker = null; // who spoke last in this scene: 'narrator', a human, or null
  let actionEnd = 0;
  let floor = 0; // the start of the scene, or the end of a beat that waits
  const joinAt = {};
  const r = t => Math.round(t * 100) / 100;
  take.forEach((b, i) => {
    if (b.scene && b.when) {
      // A scene that an event of the agent starts: it keeps its place and stops nothing.
      b.at = r(Math.max(speechEnd, floor) + 0.3);
    } else if (b.scene) {
      b.at = i === 0 ? 0 : r(Math.max(speechEnd + 0.5, actionEnd + (b.gap ?? 0.6)));
      floor = b.at;
      speaker = null;
    } else if (b.say || b.voice) {
      const who = b.say ? 'narrator' : b.voice;
      // A human needs a pause before their next sentence, or the ears take both for one. Between
      // a human and the narrator there is room for the start of the ears, which varies.
      const usual = speaker === null ? 0 : who === speaker ? (b.voice ? 1.4 : 0.45) : (b.voice || speaker !== 'narrator' ? 0.9 : 0.45);
      let at = Math.max(floor + 0.4, speechEnd + (b.gap ?? usual));
      if (b.after === 'actions') at = Math.max(at, actionEnd + 0.3);
      if (b.voice) {
        if (joinAt[who] === undefined) throw new Error(`${who} speaks before joining`);
        at = Math.max(at, joinAt[who] + 1.6);
      }
      b.at = r(at);
      speechStart = b.at;
      speechEnd = b.at + seconds(who, b.say || b.text);
      speaker = who;
    } else if (b.waitFor) {
      b.at = r(Math.max(speechEnd, actionEnd) + 0.2);
      actionEnd = speechEnd = floor = b.at;
      speaker = null;
    } else if (b.wait) {
      b.at = r(Math.max(speechEnd, actionEnd) + (typeof b.wait === 'number' ? b.wait : 1));
    } else {
      let anchor = floor + 0.4;
      if (b.after === 'speech') anchor = speechEnd + (b.gap ?? 0.4);
      else if (speaker === 'narrator') anchor = speechStart + (b.gap ?? 0.5);
      else if (speaker) anchor = speechEnd + (b.gap ?? 0.6);
      b.at = r(Math.max(anchor, actionEnd + 0.3));
      actionEnd = b.at + lengthOf(b) + (b.hold || 0);
      if (b.join) joinAt[b.join] = b.at;
      if (b.ears) joinAt[b.ears] = b.at;
    }
  });
  return take;
}

module.exports = { schedule, CPS };
