// The shoot: starts a hub, creates the cast, plays the take of the screenplay in real time and
// films it. The result is the footage: screenshots of three "cameras" (Ada's terminal, the agent
// terminal, the browser) with their times, and footage.json with what happened when.
// render.js cuts the film from it. See README.md.
'use strict';

const fs = require('fs');
const path = require('path');
const crypto = require('crypto');
const { spawn, execFileSync } = require('child_process');
const { chromium } = require('playwright');
const { paths, launchOptions, screenplayName } = require('./lib/common');
const voice = require('./lib/voice');
const { schedule, CPS } = require('./lib/schedule');
const { buildVoiceWavs } = require('./lib/wav');
const name = screenplayName();
const sp = require(`./screenplays/${name}`);

const P = paths(name);
const PORT = Number(process.env.DEMO_VIDEO_PORT || 8749);
const HUB = `https://localhost:${PORT}`;
// The time from the start of a client with ears until its WAV plays, in seconds. The report at
// the end of the shoot shows how far each sentence was from its planned time.
// The time from the start of a client until its WAV plays, in seconds. It varies by up to a second
// from shoot to shoot. After the take, the shoot moves the voices of the film to where the log says
// the ears heard them; a screenplay leaves 1.5 s between a human and the narrator for this.
const EARS_LATENCY = { view: 0.3, plain: 0.1 };

// The sizes of the two terminals, in characters. A screenplay may set its own.
const TUI = { cols: 104, rows: 26, ...(sp.terminals || {}).tui };
const SHELL = { cols: 76, rows: 8, ...(sp.terminals || {}).shell };

// Who plays an agent that "office agent run" starts: "model" is a real harness with a model
// (Claude Code), "script" is the stand-in lib/harness.js. Default: the model if Claude Code is here.
const onPath = program => (process.env.PATH || '').split(path.delimiter).some(d => fs.existsSync(path.join(d, program)));
const AGENT = process.env.DEMO_VIDEO_AGENT || (sp.harness && onPath('claude') ? 'model' : 'script');
// Lines that a harness writes next to the log of the runner; the terminal of the film leaves them out.
const HARNESS_NOISE = /^(\[idle-compaction\]|Unexpected case:|npm (warn|notice))/;

// With a speech clip for every sentence, the film has sound and the ears hear the clips.
const SOUND = voice.complete(sp);
// The screenplay gives the order of the beats; the clock of the take sets their times.
schedule(sp.take, (role, text) => voice.clipOf(sp, role, text).seconds);

// The spoken sentences of the take with their planned times, and the pairs that would overlap.
function speechPlan() {
  const spoken = sp.take.filter(b => b.say || b.voice).map(b => {
    const role = b.say ? 'narrator' : b.voice;
    const text = b.say || b.text;
    return { at: b.at, role, text, end: b.at + voice.clipOf(sp, role, text).seconds };
  });
  const clashes = [];
  spoken.forEach((s, i) => {
    if (i && s.at < spoken[i - 1].end + 0.25) clashes.push(`"${s.text}" (${s.at}) starts before "${spoken[i - 1].text}" has ended (${spoken[i - 1].end.toFixed(1)})`);
  });
  return { spoken, clashes };
}

const sleep = ms => new Promise(r => setTimeout(r, ms));
const children = new Set();

function fail(msg) {
  console.error(`shoot: ${msg}`);
  process.exit(1);
}

// --- the office programs --------------------------------------------------------------------

function envOf(who, session) {
  const home = path.join(P.work, 'home', who);
  fs.mkdirSync(home, { recursive: true });
  const env = {
    PATH: `${P.bin}:${process.env.PATH}`,
    HOME: home,
    TERM: 'xterm-256color',
    COLORTERM: 'truecolor',
    LANG: 'C.UTF-8',
    OFFICE_HUB: HUB,
    OFFICE_CA_CERT: path.join(P.work, 'hub', 'tls.crt'),
    OFFICE_KEY: path.join(P.work, 'keys', `${who}.pem`),
    OFFICE_RUNTIME_DIR: path.join(P.work, 'rt', who),
    OFFICE_NO_UPDATE_CHECK: '1',
  };
  if (who !== 'root') env.OFFICE_TENANT = sp.TENANT;
  if (session) env.OFFICE_SESSION = session;
  return env;
}

// Runs the office CLI as a participant and returns its output.
function office(who, args, { session, input, program = 'office' } = {}) {
  return new Promise(resolve => {
    const p = spawn(path.join(P.bin, program), args, { env: envOf(who, session), cwd: P.files, stdio: ['pipe', 'pipe', 'pipe'] });
    let out = '';
    let err = '';
    p.stdout.on('data', d => { out += d; });
    p.stderr.on('data', d => { err += d; });
    p.on('close', code => resolve({ code, out, err }));
    p.stdin.end(input || '');
  });
}

// Runs another command of the screenplay as a participant, for example to look at a file.
function plain(who, cmd) {
  return new Promise(resolve => {
    const p = spawn('sh', ['-c', cmd], { env: envOf(who), cwd: P.files, stdio: ['ignore', 'pipe', 'pipe'] });
    let out = '';
    let err = '';
    p.stdout.on('data', d => { out += d; });
    p.stderr.on('data', d => { err += d; });
    p.on('close', code => resolve({ code, out, err }));
  });
}

// Like office, but a failure ends the shoot.
async function must(who, args, opts) {
  const r = await office(who, args, opts);
  if (r.code !== 0) fail(`office ${args.join(' ')} (as ${who}) failed:\n${r.err || r.out}`);
  return r.out.trim();
}

async function startHub() {
  const dir = path.join(P.work, 'hub');
  fs.mkdirSync(dir, { recursive: true });
  const key = path.join(dir, 'signing.key');
  execFileSync(path.join(P.bin, 'office-hub'), ['keygen', key], { stdio: 'ignore' });
  fs.mkdirSync(path.join(P.work, 'keys'), { recursive: true });
  const pub = {};
  for (const who of ['root', ...Object.keys(sp.cast)]) {
    const out = await must(who, ['key', 'create']);
    pub[who] = (out.match(/^public key:\s*(\S+)/m) || [])[1];
    if (!pub[who]) fail(`no public key for ${who}`);
  }
  const log = fs.createWriteStream(path.join(P.work, 'hub.log'));
  const hub = spawn(path.join(P.bin, 'office-hub'), [
    '-data-dir', dir, '-addr', `127.0.0.1:${PORT}`, '-signing-key', key,
    '-first-system-admin', `root=${pub.root}`, '-tls-hosts', 'localhost,127.0.0.1', '-public-url', HUB,
  ], { env: { PATH: process.env.PATH, HOME: path.join(P.work, 'home', 'hub') }, stdio: ['ignore', 'pipe', 'pipe'] });
  children.add(hub);
  let text = '';
  for (const s of [hub.stdout, hub.stderr]) s.on('data', d => { text += d; log.write(d); });
  for (let i = 0; i < 100 && !text.includes('listening'); i++) {
    if (hub.exitCode !== null) fail(`the hub stopped:\n${text}`);
    await sleep(100);
  }
  if (!text.includes('listening')) fail(`the hub did not start:\n${text}`);
  return pub;
}

async function createCast(pub) {
  for (const [who, c] of Object.entries(sp.cast)) {
    await must('root', ['admin', 'user', 'create', who, pub[who], '--name', c.name, '--kind', c.kind]);
  }
  await must('root', ['admin', 'tenant', 'create', sp.TENANT, 'ada', '--name', 'Acme']);
  for (const who of Object.keys(sp.cast)) {
    if (who !== 'ada') await must('root', ['admin', 'member', 'set', sp.TENANT, who]);
  }
}

// What the team has before the film starts: earlier meetings with their records, and wiki pages.
async function playBackstory() {
  for (const b of sp.backstory.sessions) {
    const s = { session: b.session };
    await must('ada', ['meeting', 'join', b.session, '--no-view'], s);
    await must('memo', ['meeting', 'join', b.session], s);
    for (const [who, text] of b.lines) await must(who, ['say', text], s);
    for (const d of b.decisions || []) {
      const args = ['decision', 'record', '--session', b.session, '--title', d.title];
      if (d.context) args.push('--context', d.context);
      if (d.consequences) args.push('--consequences', d.consequences);
      await must('memo', [...args, d.text], s);
    }
    for (const n of b.notes || []) await must('memo', ['note', 'add', '--session', b.session, '--tag', n.tag, n.text], s);
    await must('memo', ['minutes', 'update', '--file', '-'], { ...s, input: b.minutes });
    await must('ada', ['meeting', 'end'], s);
    await must('ada', ['session', 'release', b.session], s);
  }
  for (const page of sp.backstory.pages) {
    await must('curator', ['document', 'create', page.path, '--file', '-'], { input: page.text });
  }
}

// --- terminals ------------------------------------------------------------------------------

const PROMPT_COLOR = { ada: 81, memo: 215, archie: 114, curator: 141 };
const prompt = who => `\x1b[1m\x1b[38;5;${PROMPT_COLOR[who] || 81}m${who}\x1b[0m\x1b[38;5;103m ~/acme\x1b[0m \x1b[38;5;141m❯\x1b[0m `;

// A deterministic stand-in for the rhythm of a typing hand.
let seed = 7;
function jitter() {
  seed = (seed * 1103515245 + 12345) & 0x7fffffff;
  return seed / 0x7fffffff;
}

class Terminal {
  constructor(page, size) {
    this.page = page;
    this.size = size;
    this.queue = Promise.resolve();
  }

  static async open(context, { cols, rows, fontSize }) {
    const page = await context.newPage();
    await page.goto(`file://${path.join(__dirname, 'term', 'term.html')}?cols=${cols}&rows=${rows}&size=${fontSize}`);
    await page.evaluate(() => window.ready);
    const size = await page.evaluate(() => window.size());
    await page.setViewportSize(size);
    return new Terminal(page, size);
  }

  // Writes are queued, so the bytes of a program arrive in order.
  write(data) {
    const b64 = Buffer.from(data).toString('base64');
    this.queue = this.queue.then(() => this.page.evaluate(d => window.feed(d), b64)).catch(() => {});
    return this.queue;
  }

  // Types by the clock: a slow page must not slow the hand down, so letters that are due go out
  // together.
  async type(text) {
    const chars = [...text];
    const due = [];
    let at = 0;
    for (const ch of chars) {
      at += (1000 / CPS) * (0.6 + jitter() * 0.8);
      due.push(at);
    }
    const start = Date.now();
    let i = 0;
    while (i < chars.length) {
      const elapsed = Date.now() - start;
      let chunk = '';
      while (i < chars.length && due[i] <= elapsed) chunk += chars[i++];
      if (chunk) await this.write(chunk);
      else await sleep(Math.max(1, due[i] - elapsed));
    }
  }
}

// What a command printed, as the terminal shows it: the working directory of the shoot is not
// part of the story, so its paths become short ones.
function shown(who, text) {
  return text.split(path.join(P.work, 'rt', who)).join('~/.office').split(P.work).join('~').replace(/\r?\n/g, '\r\n');
}

// Splits a command line of the screenplay into arguments. It knows double quotes and nothing else.
function argsOf(cmd) {
  const args = [];
  const re = /"([^"]*)"|(\S+)/g;
  let m;
  while ((m = re.exec(cmd))) args.push(m[1] !== undefined ? m[1] : m[2]);
  if (args[0] !== 'office') fail(`the screenplay runs only office commands: ${cmd}`);
  return args.slice(1);
}

// The ID of the guest of the take, from Ada's log of the session.
function guestId() {
  const file = path.join(P.work, 'rt', 'ada', sp.SESSION, 'ada.jsonl');
  if (!fs.existsSync(file)) return '';
  const ids = fs.readFileSync(file, 'utf8').match(/guest:[A-Za-z0-9_-]+/g) || [];
  return ids.pop() || '';
}

// --- the take -------------------------------------------------------------------------------

async function main() {
  const { spoken, clashes } = speechPlan();
  if (process.argv.includes('--plan')) {
    // The plan of the speech, to set the times of a screenplay without a shoot.
    for (const s of spoken) console.log(`${s.at.toFixed(1).padStart(6)} to ${s.end.toFixed(1).padStart(6)}  ${s.role.padEnd(8)}  ${s.text}`);
    console.log(SOUND ? 'plan: with the real lengths of the speech clips' : 'plan: with guessed lengths; "node voices.js" makes the speech clips');
    for (const c of clashes) console.log(`plan: ${c}`);
    process.exit(clashes.length ? 1 : 0);
  }
  if (clashes.length) fail(`two voices would speak at the same time:\n${clashes.join('\n')}`);
  for (const program of ['office', 'office-hub', 'office-fakewhisper']) {
    if (!fs.existsSync(path.join(P.bin, program))) fail(`${path.join(P.bin, program)} is missing; run "make build build-fake" first`);
  }
  if (!P.vadModel) fail('no VAD model found; set OFFICE_VAD_MODEL, run "make models", or build whisper.cpp ("make whisper"), which brings a small one');
  fs.rmSync(P.work, { recursive: true, force: true });
  fs.rmSync(P.footage, { recursive: true, force: true });
  fs.mkdirSync(P.files, { recursive: true });
  fs.mkdirSync(P.footage, { recursive: true });
  for (const [name, text] of Object.entries(sp.files || {})) fs.writeFileSync(path.join(P.files, name), text);
  if (sp.harness) {
    // The stand-in for the agent harness, under the name that the screenplay types (lib/harness.js).
    const dir = path.join(P.work, 'bin');
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, sp.harness.script.split(' ')[0]), `#!/bin/sh\nexec "${process.execPath}" "${path.join(__dirname, 'lib', 'harness.js')}" "$@"\n`, { mode: 0o755 });
    fs.writeFileSync(path.join(P.work, 'harness.json'), JSON.stringify(sp.harness.rules));
  }

  console.log(`shoot: hub, cast and backstory; the film is ${SOUND ? 'with sound' : 'silent ("node voices.js" makes the speech clips)'}`);
  const pub = await startHub();
  await createCast(pub);
  await playBackstory();

  // The voices: one WAV per human, with speech where the screenplay has a sentence.
  const joinAt = {};
  for (const b of sp.take) {
    if (b.join) joinAt[b.join] = b.at;
    if (b.ears) joinAt[b.ears] = b.at;
  }
  const voices = sp.take.filter(b => b.voice).map(b => {
    const c = voice.clipOf(sp, b.voice, b.text);
    return { who: b.voice, text: b.text, at: b.at, dur: c.seconds, file: SOUND ? c.file : null };
  });
  const takeEnd = sp.take[sp.take.length - 1].at + 30; // room for beats that wait
  const withView = Object.fromEntries(sp.take.filter(b => b.join).map(b => [b.join, true]));
  const wavs = buildVoiceWavs({ voices, joinAt, latency: who => (withView[who] ? EARS_LATENCY.view : EARS_LATENCY.plain), takeEnd, dir: P.files, speech: P.speech, pause: SOUND ? 1.3 : 0.9 });

  const browser = await chromium.launch(launchOptions());
  const termContext = await browser.newContext({ deviceScaleFactor: 2 });
  const webContext = await browser.newContext({ deviceScaleFactor: 1.5, ignoreHTTPSErrors: true, viewport: { width: 1280, height: 800 } });
  const tui = await Terminal.open(termContext, { cols: TUI.cols, rows: TUI.rows, fontSize: 16 });
  const shell = await Terminal.open(termContext, { cols: SHELL.cols, rows: SHELL.rows, fontSize: 16 });
  const web = await webContext.newPage();
  await web.setContent('<body style="background:#fff"></body>');

  const footage = {
    agent: AGENT, scenes: [], narration: [], voices: [], keys: [], clicks: [], urls: [], shellWho: [], tuiTitle: [], cuts: [],
    cameras: {
      tui: { width: tui.size.width, height: tui.size.height, frames: [] },
      shell: { width: shell.size.width, height: shell.size.height, frames: [] },
      browser: { width: 1280, height: 800, frames: [] },
    },
  };

  let t0 = 0;
  const now = () => (Date.now() - t0) / 1000;
  const until = async at => {
    const ms = at * 1000 - (Date.now() - t0);
    if (ms > 0) await sleep(ms);
  };

  // A camera takes screenshots as fast as it can and keeps one only when the picture changed.
  let rolling = true;
  const newest = {}; // the time of the newest picture that a beat took itself
  // Takes a picture now. A screenshot that started while a page was loading can hang for a
  // moment, so a beat that changes the page takes the picture of the result itself.
  async function snap(name, page) {
    for (let i = 0; i < 5; i++) {
      try {
        const t = now();
        const buf = await page.screenshot({ type: 'png', timeout: 1500 });
        const f = `${name}-${crypto.createHash('sha1').update(buf).digest('hex').slice(0, 16)}.png`;
        if (!fs.existsSync(path.join(P.footage, f))) fs.writeFileSync(path.join(P.footage, f), buf);
        footage.cameras[name].frames.push({ t: Number(t.toFixed(3)), f });
        newest[name] = t;
        return;
      } catch (e) {
        await sleep(100);
      }
    }
  }
  const cameraErrors = {};
  const cameraLast = {};
  async function camera(name, page) {
    const frames = footage.cameras[name].frames;
    let last = '';
    while (rolling) {
      const t = Math.max(0, now());
      let buf;
      try {
        buf = await page.screenshot({ type: 'png', timeout: 700, animations: 'allow', caret: 'initial' });
      } catch (e) {
        // A page that loads another one cannot be photographed for a moment.
        cameraErrors[name] = (cameraErrors[name] || 0) + 1;
        cameraLast[name] = String(e.message).split('\n')[0];
        await sleep(30);
        continue;
      }
      const hash = crypto.createHash('sha1').update(buf).digest('hex').slice(0, 16);
      if (hash !== last && t >= (newest[name] || 0)) {
        last = hash;
        const f = `${name}-${hash}.png`;
        if (!fs.existsSync(path.join(P.footage, f))) fs.writeFileSync(path.join(P.footage, f), buf);
        frames.push({ t: Number(t.toFixed(3)), f });
      }
      await sleep(40);
    }
  }

  // Ada's terminal starts with a prompt; the agent terminal too.
  await tui.write(prompt('ada'));
  let shellOwner = (sp.take.find(b => b.shell) || { shell: 'memo' }).shell;
  await shell.write(prompt(shellOwner));
  footage.shellWho.push({ t: 0, who: shellOwner });
  footage.tuiTitle.push({ t: 0, text: 'ada · zsh' });
  let keptLink = ''; // the link that a command with "keep" printed
  let live = null; // a command in the agent terminal that keeps running
  let liveText = ''; // all that it printed
  let offset = 0; // seconds that the take is behind the screenplay, after beats that wait
  const pendingScenes = []; // scenes that start when the agent terminal prints something

  const offsetAt = {}; // the offset when each human joined: their voices keep it
  let adaView = null; // the session view of Ada: a client in a pseudo terminal
  const earsOf = {};
  let portalOpen = false;

  function startEars(who, withView) {
    const transcript = path.join(P.files, `${who}.txt`);
    const args = ['meeting', 'join', sp.SESSION, '--wav', wavs[who], '--language', 'english', '--no-voice-print'];
    // A real voice pauses inside a sentence. A longer end silence keeps the sentence in one piece.
    if (SOUND) args.push('--end-silence', '800ms');
    const env = { ...envOf(who, sp.SESSION), OFFICE_FAKE_TRANSCRIPT: transcript, OFFICE_VAD_MODEL: P.vadModel };
    const program = path.join(P.bin, 'office-fakewhisper');
    let p;
    if (withView) {
      // "script" gives the client a pseudo terminal, so that it shows the session view.
      const line = `stty rows ${TUI.rows} cols ${TUI.cols}; exec "${program}" ${args.map(a => `"${a}"`).join(' ')}`;
      p = spawn('script', ['-qfec', line, '/dev/null'], { env, cwd: P.files, stdio: ['pipe', 'pipe', 'pipe'] });
      p.stdout.on('data', d => tui.write(d));
    } else {
      p = spawn(program, args, { env, cwd: P.files, stdio: ['pipe', 'pipe', 'pipe'] });
      const log = fs.createWriteStream(path.join(P.work, `ears-${who}.log`));
      p.stdout.pipe(log);
      p.stderr.pipe(log);
    }
    p.stdin.on('error', () => {});
    children.add(p);
    earsOf[who] = p;
    return p;
  }

  async function runBeat(b) {
    if (b.scene) {
      const scene = { t: now(), id: b.scene, layout: b.layout, kicker: b.kicker, title: b.title, sub: b.sub };
      if (b.when) {
        // The scene starts when the command in the agent terminal prints this, not by the clock.
        // Nothing waits for it. It starts at its place in the take at the latest.
        const from = liveText.length;
        const re = new RegExp(b.when.output);
        scene.t = null;
        pendingScenes.push(scene);
        const watch = setInterval(() => {
          if (scene.t !== null) return clearInterval(watch);
          if (re.test(liveText.slice(from))) scene.t = now();
        }, 50);
      }
      // A scene that still waits gives way to the next one.
      for (const p of pendingScenes) if (p !== scene && p.t === null) p.t = now() - 0.01;
      footage.scenes.push(scene);
    } else if (b.type) {
      await tui.type(b.type);
      if (b.run === false) return;
      await sleep(180);
      await tui.write('\r\n');
      const r = await office('ada', argsOf(b.type), { session: sp.SESSION });
      if (r.code !== 0) fail(`${b.type} failed: ${r.err}`);
      await tui.write(shown('ada', r.out + r.err) + prompt('ada'));
    } else if (b.join) {
      await tui.write('\r\n');
      footage.tuiTitle.push({ t: now(), text: `ada · office meeting join ${sp.SESSION} --mic` });
      offsetAt[b.join] = offset;
      adaView = startEars(b.join, true);
      adaView.on('close', async () => {
        await tui.write('\x1b[?1049l\x1b[0m\x1b[2J\x1b[H' + prompt('ada'));
      });
    } else if (b.ears) {
      offsetAt[b.ears] = offset;
      startEars(b.ears, false);
    } else if (b.say) {
      // The narrator: only the film hears it.
      // It speaks at its planned time, also when an action before it took longer.
      footage.narration.push({ t: b.at + offset, text: b.say });
    } else if (b.voice) {
      if (offset !== (offsetAt[b.voice] || 0)) fail(`"${b.text}" comes after a beat that waits; the WAV of ${b.voice} cannot wait. Let ${b.voice} join after it`);
      footage.voices.push({ t: b.at + (offsetAt[b.voice] || 0), dur: voices.find(v => v.who === b.voice && v.text === b.text).dur, who: b.voice, name: sp.cast[b.voice].name, text: b.text });
    } else if (b.shell) {
      if (b.shell !== shellOwner) {
        // Another agent: its own terminal, so the old lines go.
        shellOwner = b.shell;
        await shell.write('\x1b[2J\x1b[H' + prompt(b.shell));
        footage.shellWho.push({ t: now(), who: b.shell });
        await sleep(250);
      }
      const cmd = b.cmd.replace('{harness}', sp.harness ? sp.harness[AGENT] : '').replace('{guest}', guestId());
      await shell.type(cmd);
      await sleep(180);
      await shell.write('\r\n');
      if (b.live) {
        // A command that stays, such as "office agent run": it gets a pseudo terminal, so that it
        // can ask its question, and the harness of the screenplay in its PATH.
        // A real harness needs the environment of this computer: its login and its caches.
        const base = AGENT === 'model' ? { ...process.env, ...envOf(b.shell, sp.SESSION), HOME: process.env.HOME } : envOf(b.shell, sp.SESSION);
        const env = { ...base, OFFICE_RUNTIME_DIR: path.join(P.work, 'rt', `${b.shell}-agent`) };
        // The client keeps what its user confirmed in its configuration folder. A folder of the
        // shoot makes every shoot the first start, so the runner shows the role and asks.
        env.XDG_CONFIG_HOME = path.join(P.work, 'home', b.shell, '.config');
        env.PATH = `${path.join(P.work, 'bin')}:${env.PATH}`;
        env.DEMO_HARNESS_SCRIPT = path.join(P.work, 'harness.json');
        env.DEMO_HARNESS_RECORD = path.join(P.work, 'harness-record.jsonl');
        const line = `stty rows ${SHELL.rows} cols ${SHELL.cols}; exec office ${argsOf(cmd).map(a => `"${a}"`).join(' ')}`;
        live = spawn('script', ['-qfec', line, '/dev/null'], { env, cwd: P.files, stdio: ['pipe', 'pipe', 'pipe'] });
        // Whole lines go to the terminal, without the noise of the harness. A line without an end,
        // such as the question "Run it? [y/N]", follows after a moment.
        let rest = '';
        let timer = null;
        let runnerLogs = false;
        let folding = 0; // 0 before the block, a line count inside it, -1 after it
        const show = text => shell.write(shown(`${b.shell}-agent`, text));
        live.stdout.on('data', d => {
          liveText += d;
          clearTimeout(timer);
          const lines = (rest + d).split('\n');
          rest = lines.pop();
          for (const raw of lines) {
            const l = raw.replace(/\r$/, '');
            // Once the runner logs, only its own lines are shown: what a harness prints next to
            // them differs from version to version.
            if (l.startsWith('office agent:')) runnerLogs = true;
            else if (runnerLogs) continue;
            if (HARNESS_NOISE.test(l)) continue;
            // "fold" shows the first lines of a long block and leaves the rest out, with a mark.
            if (b.fold) {
              if (folding === 0 && new RegExp(b.fold.from).test(l)) folding = 1;
              else if (folding > 0 && new RegExp(b.fold.to).test(l)) folding = -1;
              else if (folding > 0 && folding++ > b.fold.keep) {
                if (folding === b.fold.keep + 2) show('  \x1b[38;5;103m[…]\x1b[0m\n');
                continue;
              }
            }
            show(l + '\n');
          }
          timer = setTimeout(() => {
            if (rest && !runnerLogs && !/^[\[Un]/.test(rest)) { show(rest); rest = ''; }
          }, 150);
        });
        live.stdin.on('error', () => {});
        children.add(live);
        return;
      }
      const session = b.shell === 'curator' ? undefined : sp.SESSION;
      const r = cmd.startsWith('office ') ? await office(b.shell, argsOf(cmd), { session }) : await plain(b.shell, cmd);
      if (r.code !== 0) fail(`${cmd} (as ${b.shell}) failed: ${r.err}`);
      if (b.keep) keptLink = ((r.out + r.err).match(/https:\/\/\S+/g) || []).pop() || '';
      // A link with a one-time code is long: the terminal of the film shows its start.
      const text = b.keep ? (r.out + r.err).replace(/(https:\/\/\S+\?code=\S{6})\S+/g, '$1…') : r.out + r.err;
      await shell.write(shown(b.shell, text) + prompt(b.shell));
    } else if (b.run) {
      // A command off camera, for what the film needs but does not show.
      const r = await office(b.run, argsOf(b.cmd), { session: sp.SESSION });
      if (r.code !== 0) fail(`${b.cmd} (as ${b.run}) failed: ${r.err}`);
    } else if (b.fill) {
      // Type into a field of the page, letter by letter.
      const field = web.locator(b.fill).first();
      await field.waitFor({ state: 'visible', timeout: 8000 });
      const box = await field.boundingBox();
      footage.clicks.push({ t: now() + 0.05, x: box.x + 40, y: box.y + box.height / 2 });
      await field.click();
      for (const ch of b.text) {
        await field.pressSequentially(ch);
        await sleep((1000 / 16) * (0.6 + jitter() * 0.8));
      }
      await snap('browser', web);
    } else if (b.arrive) {
      // The page goes on by itself, for example from the waiting room into the meeting.
      const start = now();
      while (!web.url().includes(b.arrive)) {
        if (now() - start > 20) fail(`the browser did not arrive at ${b.arrive}; it is at ${web.url()}`);
        await sleep(100);
      }
      await web.waitForLoadState('networkidle').catch(() => {});
      await snap('browser', web);
      footage.urls.push({ t: now(), url: web.url().replace(/^https:\/\//, '').replace(/\?.*$/, '') });
    } else if (b.waitFor) {
      // Wait for something that takes as long as it takes: a line of the command in the agent
      // terminal, or an event in the log of the session. Later beats move by the time it took.
      const start = now();
      const from = liveText.length;
      const w = b.waitFor;
      const happened = () => {
        if (w.output) return new RegExp(w.output).test(liveText.slice(from));
        const file = path.join(P.work, 'rt', 'ada', sp.SESSION, 'ada.jsonl');
        if (!fs.existsSync(file)) return false;
        return fs.readFileSync(file, 'utf8').split('\n').filter(Boolean).map(l => JSON.parse(l))
          .some(e => e.type === w.event && e.actorParticipantId === w.who && (Date.parse(e.time) - t0) / 1000 > start);
      };
      while (!happened()) {
        if (now() - start > (b.timeout || 60)) fail(`waited ${b.timeout || 60} s for ${JSON.stringify(w)}; the agent terminal showed:\n${liveText.slice(-1500)}`);
        await sleep(100);
      }
      const waited = now() - start;
      offset += waited;
      // The film leaves a long wait out (render: a cut).
      // "cut: {keep: 4}" shows the first 4 seconds of the wait, for an agent that is at work.
      const keep = (b.cut && b.cut.keep) || 1.2;
      if (b.cut && waited > keep + 4.5) footage.cuts.push({ from: start + keep, to: now() - 0.5 });
      console.log(`shoot: waited ${waited.toFixed(1)} s for ${w.output || `${w.event} of ${w.who}`}`);
    } else if (b.answer) {
      // An answer to the question of the command that runs in the agent terminal.
      if (b.label) footage.keys.push({ t: now(), label: b.label, who: sp.cast[shellOwner].name.split(' ')[0] });
      live.stdin.write(b.answer);
    } else if (b.key) {
      if (b.label) footage.keys.push({ t: now(), label: b.label, who: 'Ada' });
      adaView.stdin.write(b.key);
      if (b.confirm) {
        await sleep(700);
        adaView.stdin.write('y');
        footage.tuiTitle.push({ t: now() + 0.3, text: 'ada · zsh' });
      }
    } else if (b.browse) {
      let url;
      if (b.browse === 'stage') {
        url = await must('ada', ['stage', 'link', '--session', sp.SESSION]);
      } else if (b.browse === 'link') {
        // The link that a command of the take printed last (a beat with "keep: true").
        if (!keptLink) fail('no command of the take has printed a link yet');
        url = keptLink;
      } else {
        if (!portalOpen) {
          await web.goto(await must('ada', ['portal', 'link']));
          portalOpen = true;
        }
        url = `${HUB}/portal/t/${sp.TENANT}${b.browse.slice('portal:'.length)}`;
      }
      await web.goto(url);
      await snap('browser', web);
      footage.urls.push({ t: now(), url: web.url().replace(/^https:\/\//, '').replace(/\?.*$/, '') });
    } else if (b.click) {
      // The visible link or tab with exactly this text; a tab may show a count after it.
      const text = new RegExp('^\\s*' + b.click.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '(\\s+\\d+)?\\s*$');
      const target = web.locator('a:visible, button:visible').filter({ hasText: text }).first();
      await target.waitFor({ state: 'visible', timeout: 5000 }).catch(() => {});
      const box = await target.boundingBox();
      if (!box) fail(`nothing to click for "${b.click}"`);
      footage.clicks.push({ t: now() + 0.05, x: box.x + Math.min(box.width / 2, 60), y: box.y + box.height / 2 });
      await sleep(50);
      await target.click();
      await web.waitForLoadState('networkidle');
      await snap('browser', web);
      if (b.scroll) {
        // Bring the part of the page that matters into view, after a look at its top.
        await sleep(900);
        await web.evaluate(y => window.scrollTo({ top: y, behavior: 'smooth' }), b.scroll);
        await sleep(700);
        await snap('browser', web);
      }
      footage.urls.push({ t: now(), url: web.url().replace(/^https:\/\//, '').replace(/\?.*$/, '') });
    }
  }

  console.log(`shoot: the take, about ${(takeEnd - 30).toFixed(0)} seconds in real time${sp.harness ? `, the agent is played by a ${AGENT}` : ''}`);
  t0 = Date.now() + 400;
  const cams = [camera('tui', tui.page), camera('shell', shell.page), camera('browser', web)];
  let late = 0;
  for (const b of sp.take) {
    await until(b.at + offset);
    const lag = now() - b.at - offset;
    if (lag > 0.25 && !b.say && !b.voice) {
      late++;
      console.log(`shoot: the beat at ${b.at} started ${lag.toFixed(2)} s late; give the beat before it more time`);
    }
    await runBeat(b);
  }
  await snap('browser', web);
  footage.duration = now();
  for (const [cam, n] of Object.entries(cameraErrors)) if (n > 20) console.log(`shoot: the camera ${cam} missed ${n} pictures: ${cameraLast[cam]}`);
  for (const p of pendingScenes) if (p.t === null) p.t = footage.duration;
  rolling = false;
  await Promise.all(cams);
  for (const cam of Object.values(footage.cameras)) cam.frames.sort((x, y) => x.t - y.t);
  await browser.close();

  // Check the take: every sentence of the screenplay must be in the log, in order, and the
  // report says how far each one was from its planned time.
  const logFile = path.join(P.work, 'rt', 'ada', sp.SESSION, 'ada.jsonl');
  const events = fs.readFileSync(logFile, 'utf8').split('\n').filter(Boolean).map(l => JSON.parse(l));
  let wrong = 0;
  const startedOff = [];
  for (const who of Object.keys(wavs)) {
    const said = events.filter(e => e.type === 'utterance.final' && e.actorParticipantId === who);
    const want = voices.filter(v => v.who === who);
    if (said.length !== want.length) {
      wrong++;
      console.log(`shoot: ${who} has ${said.length} sentences in the log, the screenplay has ${want.length}`);
    }
    const late = [];
    said.forEach((e, i) => {
      const v = want[i];
      if (!v) return;
      const at = (Date.parse(e.time) - t0) / 1000;
      late.push(at - offsetAt[who] - (v.at + v.dur));
      const text = e.utteranceFinal.text;
      const state = text === v.text ? 'ok' : 'WRONG TEXT';
      if (text !== v.text) wrong++;
      console.log(`shoot: ${who} "${v.text}" planned end ${(v.at + v.dur).toFixed(1)}, in the log at ${(at - offsetAt[who]).toFixed(1)} (${state})`);
    });
    // A shoot in which the ears started far from the plan is thrown away: the voices could overlap.
    if (late.length) {
      const mid = [...late].sort((a, b) => a - b)[Math.floor(late.length / 2)] - (SOUND ? 0.55 : 0.55);
      if (Math.abs(mid) > 0.5) startedOff.push(`${who} by ${mid.toFixed(2)} s`);
    }
    // Move the voice of the film to where the ears heard it. A sentence is in the log after the
    // end silence of the ears; a speech clip ends with about 0.3 s of silence of its own.
    if (late.length) {
      late.sort((a, b) => a - b);
      const expected = SOUND ? 0.8 - 0.3 + 0.05 : 0.5 + 0.05;
      const shift = late[Math.floor(late.length / 2)] - expected;
      for (const v of footage.voices) if (v.who === who) v.t += shift;
      console.log(`shoot: the ears heard ${who} ${Math.abs(shift).toFixed(2)} s ${shift < 0 ? 'earlier' : 'later'} than planned; the film follows`);
    }
  }
  footage.cuts.sort((a, b) => a.from - b.from);
  fs.writeFileSync(path.join(P.footage, 'footage.json'), JSON.stringify(footage, null, 1));
  const n = Object.values(footage.cameras).reduce((a, c) => a + c.frames.length, 0);
  console.log(`shoot: ${n} pictures in ${P.footage}`);
  stopAll();
  if (wrong) fail('the take does not match the screenplay; see the lines above');
  if (startedOff.length) {
    const tries = Number(process.env.DEMO_VIDEO_TRY || 1);
    if (tries >= 3) fail(`the ears started far from the plan in three shoots (${startedOff.join(', ')})`);
    console.log(`shoot: the ears started far from the plan (${startedOff.join(', ')}); shooting again`);
    const again = require('child_process').spawnSync(process.execPath, process.argv.slice(1), { stdio: 'inherit', env: { ...process.env, DEMO_VIDEO_TRY: String(tries + 1) } });
    process.exit(again.status === null ? 1 : again.status);
  }
  if (late) console.log(`shoot: ${late} beats started late; the film uses the real times, but check the result`);
}

function stopAll() {
  for (const p of children) {
    try { p.kill('SIGTERM'); } catch (e) { /* gone already */ }
  }
}

process.on('SIGINT', () => { stopAll(); process.exit(130); });
process.on('exit', stopAll);
main().then(() => process.exit(0)).catch(e => {
  console.error(e);
  stopAll();
  process.exit(1);
});
