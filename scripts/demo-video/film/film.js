// The film as a function of time. window.film.init(data) takes the footage and the texts;
// window.film.seek(t) draws the picture of second t and resolves when it is ready for a
// screenshot. The same t always gives the same picture.
'use strict';

(() => {
  const BAR = 40; // height of the title bar of a window, in its own pixels

  // Where the windows are in each layout: left, top and width on the 1920 x 1080 picture. The
  // height follows from the camera. The order is from back to front.
  const LAYOUTS = {
    tui: { tui: { x: 365, y: 212, w: 1190 } },
    shell: { shell: { x: 400, y: 212, w: 1120 } },
    'stage-shell': { browser: { x: 48, y: 212, w: 1090 }, shell: { x: 1160, y: 212, w: 720 }, tui: { x: 1160, y: 716, w: 470 } },
    stage: { browser: { x: 48, y: 212, w: 1150 }, tui: { x: 1226, y: 212, w: 646 }, shell: { x: 1180, y: 700, w: 700 } },
    browser: { browser: { x: 330, y: 204, w: 1260 } },
    'browser-tui': { browser: { x: 48, y: 212, w: 1150 }, tui: { x: 1226, y: 212, w: 646 } },
    'browser-shell': { browser: { x: 48, y: 204, w: 1150 }, shell: { x: 1180, y: 330, w: 700 } },
    'tui-shell': { tui: { x: 48, y: 212, w: 1150 }, shell: { x: 1180, y: 700, w: 700 } },
  };
  const ORDER = ['browser', 'tui', 'shell'];
  const MOVE = 0.9; // seconds that the windows take to move to a new layout

  const $ = id => document.getElementById(id);
  const clamp = (v, a = 0, b = 1) => Math.min(b, Math.max(a, v));
  const lerp = (a, b, p) => a + (b - a) * p;
  const ease = p => (p < 0.5 ? 4 * p * p * p : 1 - Math.pow(-2 * p + 2, 3) / 2);
  const easeOut = p => 1 - Math.pow(1 - p, 3);
  // 0 before a, 1 after b
  const ramp = (t, a, b) => clamp((t - a) / (b - a));
  // 1 between a and b, with fades of d seconds at both ends
  const span = (t, a, b, d = 0.4) => Math.min(ramp(t, a, a + d), 1 - ramp(t, b - d, b));
  // the last entry of a list sorted by t that is not after t
  function at(list, t) {
    let found = null;
    for (const e of list) {
      if (e.t <= t) found = e;
      else break;
    }
    return found;
  }

  let D = null;
  const win = {};
  let intro = 0;
  let takeLen = 0;

  // Takes the cuts out of the footage: every time after a cut moves forward by its length, and
  // what happened inside a cut happens at the cut.
  function applyCuts(f) {
    const cuts = f.cuts || [];
    const move = t => {
      let out = t;
      for (const c of cuts) {
        if (t >= c.to) out -= c.to - c.from;
        else if (t > c.from) out -= t - c.from;
      }
      return out;
    };
    f.skips = cuts.map(c => ({ t: move(c.from), seconds: Math.round(c.to - c.from) }));
    for (const list of [f.scenes, f.voices, f.keys, f.clicks, f.urls, f.shellWho, f.tuiTitle, f.narration || []]) for (const e of list) e.t = move(e.t);
    for (const cam of Object.values(f.cameras)) for (const e of cam.frames) e.t = move(e.t);
    f.duration = move(f.duration);
  }

  function init(data) {
    D = data;
    applyCuts(D.footage);
    intro = D.film.intro.seconds;
    takeLen = D.footage.duration;
    film.duration = intro + takeLen + D.film.outro.seconds;

    for (const name of ORDER) {
      const cam = D.footage.cameras[name];
      if (!cam) continue;
      const el = document.createElement('div');
      el.className = `window ${name}`;
      el.style.width = `${cam.width}px`;
      el.innerHTML = `<div class="bar"><span class="dot"></span><span class="dot"></span><span class="dot"></span><span class="label"></span>${name === 'shell' ? '<span class="who"></span>' : ''}</div><img width="${cam.width}" height="${cam.height}">`;
      $('windows').appendChild(el);
      win[name] = { el, cam, img: el.querySelector('img'), label: el.querySelector('.label'), who: el.querySelector('.who'), shown: '', native: { w: cam.width, h: cam.height + BAR } };
    }

    $('hook').innerHTML = D.film.intro.hook.map(l => `<div>${l}</div>`).join('');
    $('brand-text').textContent = D.film.intro.name;
    $('tagline').textContent = D.film.intro.tagline;
    const cast = D.film.intro.cast;
    if (cast) {
      $('cast-kicker').textContent = cast.kicker;
      $('cast-title').textContent = cast.title;
      $('cast-line').textContent = cast.line;
      $('cast-people').innerHTML = cast.people.map(p => `<div class="person ${p.kind}"><div class="face">${p.name.split(' ').map(w => w[0]).join('').slice(0, 2)}</div><div class="name">${p.name}</div><div class="kind">${p.kind} · ${p.role}</div><div class="does">${p.does}</div></div>`).join('');
    }
    $('claim').innerHTML = D.film.outro.claim.map(l => `<div>${l}</div>`).join('');
    $('cta-label').textContent = D.film.outro.label;
    $('command').textContent = D.film.outro.command;
    $('link').textContent = D.film.outro.link;
    const note = D.film.outro.note;
    $('note').textContent = typeof note === 'string' ? note : note[D.footage.agent];
    $('voice-tag').textContent = D.film.voiceTag;
    $('voice-bars').innerHTML = '<i></i>'.repeat(14);

    // The grain: noise with a fixed seed, drawn once.
    const c = document.createElement('canvas');
    c.width = 480;
    c.height = 270;
    const g = c.getContext('2d');
    const px = g.createImageData(c.width, c.height);
    let n = 12345;
    for (let i = 0; i < px.data.length; i += 4) {
      n = (n * 1103515245 + 12345) & 0x7fffffff;
      px.data[i] = px.data[i + 1] = px.data[i + 2] = n & 0xff;
      px.data[i + 3] = 255;
    }
    g.putImageData(px, 0, 0);
    $('grain').style.background = `url(${c.toDataURL()})`;
    return film.duration;
  }

  // The place of a window at take time tt: between the layout of the scene before and the
  // layout of this scene while the windows move.
  function place(name, tt) {
    const scenes = D.footage.scenes;
    let i = -1;
    scenes.forEach((s, k) => { if (s.t <= tt) i = k; });
    if (i < 0) return null;
    const cur = (LAYOUTS[scenes[i].layout] || {})[name];
    const prev = i > 0 ? (LAYOUTS[scenes[i - 1].layout] || {})[name] : null;
    const p = ease(ramp(tt, scenes[i].t, scenes[i].t + MOVE));
    if (cur && prev) return { x: lerp(prev.x, cur.x, p), y: lerp(prev.y, cur.y, p), w: lerp(prev.w, cur.w, p), o: 1 };
    if (cur) return { x: cur.x, y: cur.y + (1 - p) * 40, w: cur.w, o: p };
    if (prev) return { x: prev.x, y: prev.y + p * 30, w: prev.w, o: 1 - p };
    return null;
  }

  async function seek(t) {
    const tt = t - intro; // the time of the take
    const pending = [];

    // Background: two glows that drift slowly.
    $('glow-a').style.transform = `translate(${-550 + 120 * Math.sin(t * 0.11)}px, ${-720 + 60 * Math.cos(t * 0.09)}px)`;
    $('glow-b').style.transform = `translate(${850 + 140 * Math.cos(t * 0.08)}px, ${80 + 80 * Math.sin(t * 0.1)}px)`;

    // The windows. They leave when the outro starts.
    const leave = 1 - ramp(tt, takeLen - 0.2, takeLen + 0.5);
    const takeT = clamp(tt, 0, takeLen);
    const placed = {};
    for (const name of ORDER) {
      const w = win[name];
      if (!w) continue;
      const pl = tt >= 0 ? place(name, takeT) : null;
      if (!pl || pl.o * leave <= 0.001) {
        w.el.style.opacity = 0;
        continue;
      }
      placed[name] = pl;
      const scale = pl.w / w.native.w;
      w.el.style.opacity = pl.o * leave;
      w.el.style.transform = `translate(${pl.x}px, ${pl.y}px) scale(${scale})`;
      const frame = at(w.cam.frames, takeT);
      if (frame && frame.f !== w.shown) {
        w.shown = frame.f;
        w.img.src = `${D.dir}/${frame.f}`;
        pending.push(w.img.decode().catch(() => {}));
      }
    }
    if (win.tui) win.tui.label.textContent = (at(D.footage.tuiTitle, takeT) || {}).text || '';
    if (win.browser) win.browser.label.textContent = (at(D.footage.urls, takeT) || {}).url || '';
    if (win.shell) {
      const who = (at(D.footage.shellWho, takeT) || {}).who || '';
      const c = D.cast[who] || {};
      win.shell.label.textContent = `${who} · ${c.kind === 'human' ? 'zsh' : 'agent'}`;
      win.shell.who.textContent = c.role || c.kind || '';
    }

    // The headline of the scene.
    const scenes = D.footage.scenes;
    let si = -1;
    scenes.forEach((s, k) => { if (s.t <= tt) si = k; });
    const head = $('headline');
    if (si >= 0 && tt < takeLen) {
      const s = { ...scenes[si], ...(D.scenes || {})[scenes[si].id] };
      const end = si + 1 < scenes.length ? scenes[si + 1].t : takeLen;
      const o = span(tt, s.t + 0.15, end, 0.45);
      $('kicker').textContent = s.kicker || '';
      $('title').textContent = s.title || '';
      $('sub').textContent = s.sub || '';
      head.style.opacity = o;
      head.style.transform = `translateY(${(1 - easeOut(ramp(tt, s.t + 0.15, s.t + 0.75))) * 18}px)`;
      $('sub').style.opacity = ramp(tt, s.t + 0.5, s.t + 1.0);
    } else {
      head.style.opacity = 0;
    }

    // The video call of the humans, in scenes that name them: who is in it, and who speaks.
    const call = $('call');
    const inCall = si >= 0 && tt < takeLen ? (D.scenes[scenes[si].id] || {}).call : null;
    if (inCall) {
      const end = si + 1 < scenes.length ? scenes[si + 1].t : takeLen;
      call.style.opacity = span(tt, scenes[si].t + 0.6, end, 0.5);
      const speaker = D.footage.voices.find(x => tt >= x.t && tt <= x.t + x.dur);
      $('call-tiles').innerHTML = inCall.map(who => {
        const name = (D.cast[who] || {}).name || who;
        return `<div class="call-tile${speaker && speaker.who === who ? ' speaking' : ''}"><div class="face">${name.split(' ').map(p => p[0]).join('')}</div>${name}</div>`;
      }).join('');
    } else {
      call.style.opacity = 0;
    }

    // The voice of a human: who speaks, a level meter, and the words as they are said.
    const voice = $('voice');
    const v = D.footage.voices.find(x => tt >= x.t - 0.3 && tt < x.t + x.dur + 1.3);
    if (v && tt < takeLen) {
      voice.style.opacity = span(tt, v.t - 0.3, v.t + v.dur + 1.3, 0.3);
      $('voice-initials').textContent = v.name.split(' ').map(p => p[0]).join('');
      $('voice-name').textContent = v.name;
      const words = v.text.split(' ');
      const said = Math.ceil(clamp((tt - v.t) / v.dur) * words.length);
      $('voice-text').innerHTML = words.map((w, k) => `<span class="${k < said ? 'said' : ''}">${w}</span>`).join(' ');
      const speaking = tt >= v.t && tt <= v.t + v.dur;
      [...$('voice-bars').children].forEach((bar, k) => {
        const level = speaking ? 0.25 + 0.75 * Math.abs(Math.sin(tt * (7 + k * 1.7) + k * 2.1) * Math.sin(tt * 3.1 + k)) : 0.12;
        bar.style.height = `${Math.round(4 + level * 22)}px`;
      });
    } else {
      voice.style.opacity = 0;
    }

    // A key that a human presses, with what it is for.
    const key = D.footage.keys.find(x => tt >= x.t - 0.5 && tt < x.t + 1.9);
    if (key) {
      $('key').style.opacity = span(tt, key.t - 0.5, key.t + 1.9, 0.3);
      const text = (D.keys || [])[D.footage.keys.indexOf(key)] || {};
      $('key-who').textContent = text.why || 'A key';
      $('key-cap').textContent = key.label;
      const down = span(tt, key.t - 0.05, key.t + 0.3, 0.1);
      $('key-cap').style.transform = `translateY(${down * 6}px)`;
    } else {
      $('key').style.opacity = 0;
    }

    // A cut: the film says how much time it left out.
    const skip = D.footage.skips.find(x => tt >= x.t - 0.1 && tt < x.t + 2.2);
    $('skip').style.opacity = skip ? span(tt, skip.t - 0.1, skip.t + 2.2, 0.3) : 0;
    if (skip) $('skip').textContent = `▸▸  ${skip.seconds} seconds later`;

    // The mouse in the browser: it moves to each place before it clicks there.
    const cursor = $('cursor');
    const clicks = D.footage.clicks;
    const pb = placed.browser;
    if (clicks.length && pb && tt > clicks[0].t - 1.6 && tt < clicks[clicks.length - 1].t + 2.5) {
      const scale = pb.w / win.browser.native.w;
      let k = clicks.findIndex(c => tt < c.t);
      if (k < 0) k = clicks.length;
      const next = clicks[Math.min(k, clicks.length - 1)];
      const from = k > 0 ? clicks[k - 1] : { x: next.x + 260, y: next.y + 240 };
      const p = k < clicks.length ? ease(ramp(tt, next.t - 1.0, next.t - 0.15)) : 1;
      const cx = lerp(from.x, next.x, p);
      const cy = lerp(from.y, next.y, p);
      cursor.style.opacity = Math.min(ramp(tt, clicks[0].t - 1.6, clicks[0].t - 1.2), 1 - ramp(tt, clicks[clicks.length - 1].t + 2.0, clicks[clicks.length - 1].t + 2.5)) * pb.o;
      cursor.style.transform = `translate(${pb.x + cx * scale}px, ${pb.y + (BAR + cy) * scale}px)`;
      const last = at(clicks, tt);
      const r = last ? ramp(tt, last.t, last.t + 0.45) : 1;
      $('ripple').style.opacity = last && r < 1 ? 1 - r : 0;
      $('ripple').style.transform = `scale(${0.3 + r})`;
    } else {
      cursor.style.opacity = 0;
    }

    // The title cards.
    const I = D.film.intro.seconds;
    const introEl = $('intro');
    introEl.style.opacity = 1 - ramp(t, I - 0.7, I);
    // Who meets whom: the people of the film, one after the other.
    const cast = D.film.intro.cast;
    if (cast) {
      const C0 = D.film.intro.castAt || 8.2;
      const step = D.film.intro.castStep || 0.45;
      $('cast').style.opacity = ramp(t, C0, C0 + 0.6);
      $('cast-line').style.opacity = ramp(t, C0 + 0.7, C0 + 1.3);
      [...$('cast-people').children].forEach((el, k) => {
        const a = C0 + 1.2 + k * step;
        el.style.opacity = ramp(t, a, a + 0.5);
        el.style.transform = `translateY(${(1 - easeOut(ramp(t, a, a + 0.6))) * 26}px)`;
      });
    }
    introEl.style.display = t < I ? '' : 'none';
    const hook = $('hook').children;
    const B = D.film.intro.brandAt || 4.1; // when the name of the film appears
    const C = D.film.intro.castAt || 8.2; // when the people appear
    $('hook').style.opacity = 1 - ramp(t, B - 0.7, B - 0.2);
    for (let k = 0; k < hook.length; k++) {
      const a = 0.4 + k * (D.film.intro.hookStep || 1.1);
      hook[k].style.opacity = ramp(t, a, a + 0.6);
      hook[k].style.transform = `translateY(${(1 - easeOut(ramp(t, a, a + 0.7))) * 22}px)`;
    }
    $('brand').style.opacity = cast ? span(t, B, C - 0.2, 0.6) : ramp(t, B, B + 0.7);
    $('brand').style.transform = `scale(${0.96 + 0.04 * easeOut(ramp(t, B, B + 1.3))})`;
    $('tagline').style.opacity = ramp(t, B + 0.8, B + 1.5);

    const to = t - intro - takeLen; // the time of the outro
    const outro = $('outro');
    outro.style.display = to > -0.1 ? '' : 'none';
    outro.style.opacity = ramp(to, 0, 0.7);
    const claim = $('claim').children;
    for (let k = 0; k < claim.length; k++) {
      const a = 0.5 + k * 0.7;
      claim[k].style.opacity = ramp(to, a, a + 0.6);
      claim[k].style.transform = `translateY(${(1 - easeOut(ramp(to, a, a + 0.7))) * 24}px)`;
    }
    const cta = D.film.outro.ctaAt || 2.4;
    $('cta').style.opacity = ramp(to, cta, cta + 0.7);
    $('cta').style.transform = `translateY(${(1 - easeOut(ramp(to, cta, cta + 0.8))) * 20}px)`;
    $('note').style.opacity = ramp(to, cta + 1.0, cta + 1.6);

    $('progress').style.width = `${(clamp(tt / takeLen) * 100).toFixed(3)}%`;
    $('progress').style.opacity = tt > 0 && tt < takeLen ? 0.9 : 0;

    await Promise.all(pending);
  }

  // The player: plays the film in the browser by the clock, with a few controls.
  function play(data) {
    init(data);
    document.body.classList.add('player');
    const fit = () => {
      const k = Math.min(innerWidth / 1920, innerHeight / 1080);
      $('film').style.transform = `scale(${k}) translate(-50%, -50%)`;
    };
    addEventListener('resize', fit);
    fit();
    for (const cam of Object.values(D.footage.cameras)) for (const f of cam.frames) new Image().src = `${D.dir}/${f.f}`;

    let t = 0;
    let playing = false;
    let last = 0;
    const bar = $('seek');
    bar.max = film.duration;
    const marks = D.footage.scenes.map(s => {
      const a = document.createElement('a');
      a.textContent = s.kicker;
      a.onclick = () => { t = intro + s.t; draw(); };
      $('chapters').appendChild(a);
      return { a, t: intro + s.t };
    });
    const clock = s => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`;
    // The sound follows the clock of the player.
    const sound = D.sound ? new Audio(D.sound) : null;
    const syncSound = () => {
      if (!sound) return;
      if (Math.abs(sound.currentTime - t) > 0.25) sound.currentTime = t;
      if (playing && sound.paused) sound.play().catch(() => {});
      if (!playing && !sound.paused) sound.pause();
    };
    function draw() {
      seek(t);
      syncSound();
      bar.value = t;
      $('clock').textContent = `${clock(t)} / ${clock(film.duration)}`;
      marks.forEach((m, k) => m.a.classList.toggle('on', t >= m.t && (k + 1 === marks.length || t < marks[k + 1].t) && t < intro + takeLen));
    }
    function tick(now) {
      if (!playing) return;
      t += (now - last) / 1000;
      last = now;
      if (t >= film.duration) { t = film.duration; set(false); }
      draw();
      requestAnimationFrame(tick);
    }
    function set(on) {
      playing = on;
      if (on && t >= film.duration) t = 0;
      document.body.classList.toggle('paused', !on);
      $('play').textContent = on ? '❚❚' : '▶';
      syncSound();
      if (on) { last = performance.now(); requestAnimationFrame(tick); }
    }
    $('play').onclick = () => set(!playing);
    bar.oninput = () => { t = Number(bar.value); draw(); };
    addEventListener('keydown', e => {
      if (e.key === ' ') { e.preventDefault(); set(!playing); }
      if (e.key === 'ArrowRight') { t = Math.min(film.duration, t + 5); draw(); }
      if (e.key === 'ArrowLeft') { t = Math.max(0, t - 5); draw(); }
    });
    draw();
    set(false);
  }

  const film = { init, seek, play, duration: 0 };
  window.film = film;
})();
