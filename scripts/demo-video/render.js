// The render: draws the film picture by picture from the footage of the shoot and encodes it
// with ffmpeg. Several browser pages draw parts of the film at the same time.
//
//   node render.js [screenplay]                 the whole film
//   node render.js [screenplay] --still 42.5    one picture, as a PNG file, to check the look
//   node render.js [screenplay] --web           the film as a web page that plays in a browser
//   node render.js [screenplay] --sound         a new mix of the sound for the video that is there
//   node render.js [screenplay] --site          the copy of the film for the documentation site
'use strict';

const fs = require('fs');
const os = require('os');
const path = require('path');
const { spawn, execFileSync } = require('child_process');
const { chromium } = require('playwright');
const { paths, launchOptions, screenplayName } = require('./lib/common');
const voice = require('./lib/voice');

const name = screenplayName();
const P = paths(name);
const sp = require(`./screenplays/${name}`);
voice.timeTitles(sp);
const FPS = sp.film.fps || 30;

// The texts of the film. They come from the screenplay now, not from the footage: after a change
// of a headline, render again; a new shoot is not needed.
function texts() {
  const scenes = {};
  for (const b of sp.take) if (b.scene) scenes[b.scene] = { kicker: b.kicker, title: b.title, sub: b.sub, call: b.call };
  const keys = sp.take.filter(b => b.label).map(b => ({ label: b.label, why: b.why }));
  return { film: sp.film, cast: sp.cast, scenes, keys };
}

async function openFilm(browser) {
  const context = await browser.newContext({ viewport: { width: 1920, height: 1080 }, deviceScaleFactor: 1 });
  const page = await context.newPage();
  await page.goto(`file://${path.join(__dirname, 'film', 'film.html')}`);
  const footage = JSON.parse(fs.readFileSync(path.join(P.footage, 'footage.json'), 'utf8'));
  const duration = await page.evaluate(d => window.film.init(d), { ...texts(), footage, dir: `file://${P.footage}` });
  await page.evaluate(() => document.fonts.ready.then(() => true));
  return { page, duration };
}

// Draws the frames first..last-1 and writes them as one video file.
async function renderPart(browser, first, last, file, onFrame) {
  const { page } = await openFilm(browser);
  const ff = spawn('ffmpeg', [
    '-loglevel', 'error', '-y', '-f', 'image2pipe', '-framerate', String(FPS), '-c:v', 'mjpeg', '-i', '-',
    '-c:v', 'libx264', '-preset', 'medium', '-crf', '18', '-pix_fmt', 'yuv420p', '-r', String(FPS), file,
  ], { stdio: ['pipe', 'inherit', 'inherit'] });
  const done = new Promise((resolve, reject) => ff.on('close', code => (code === 0 ? resolve() : reject(new Error(`ffmpeg ended with ${code}`)))));
  for (let i = first; i < last; i++) {
    await page.evaluate(t => window.film.seek(t), i / FPS);
    const jpeg = await page.screenshot({ type: 'jpeg', quality: 96 });
    if (!ff.stdin.write(jpeg)) await new Promise(r => ff.stdin.once('drain', r));
    onFrame();
  }
  ff.stdin.end();
  await done;
  await page.context().close();
}

// The film as a folder for a web server or for a double click: the page, the footage and data.js,
// which starts the player. No video file, no render.
function writeWeb() {
  const dir = path.join(path.dirname(P.video), `${name}-web`);
  fs.rmSync(dir, { recursive: true, force: true });
  fs.mkdirSync(path.join(dir, 'footage'), { recursive: true });
  const footage = JSON.parse(fs.readFileSync(path.join(P.footage, 'footage.json'), 'utf8'));
  for (const f of ['film.css', 'film.js']) fs.copyFileSync(path.join(__dirname, 'film', f), path.join(dir, f));
  fs.copyFileSync(path.join(__dirname, 'film', 'film.html'), path.join(dir, 'index.html'));
  const used = new Set(Object.values(footage.cameras).flatMap(c => c.frames.map(f => f.f)));
  for (const f of used) fs.copyFileSync(path.join(P.footage, f), path.join(dir, 'footage', f));
  const sound = voice.mix(voice.soundPlan(sp, footage), path.join(dir, 'sound.m4a'), sp.voices && sp.voices.music);
  const data = { ...texts(), footage, dir: 'footage', sound: sound ? 'sound.m4a' : null };
  fs.writeFileSync(path.join(dir, 'data.js'), `window.film.play(${JSON.stringify(data)});\n`);
  console.log(`render: ${path.join(dir, 'index.html')}`);
}

async function main() {
  if (!fs.existsSync(path.join(P.footage, 'footage.json'))) {
    console.error(`render: no footage in ${P.footage}; run the shoot first`);
    process.exit(1);
  }
  if (process.argv.includes('--web')) return writeWeb();
  if (process.argv.includes('--site')) {
    // The film for the documentation site: a smaller copy of the video and a still picture of it,
    // in docs/site/media/. They are committed, so the site needs no shoot.
    if (!fs.existsSync(P.video)) {
      console.error(`render: there is no ${P.video} yet; render the film first`);
      process.exit(1);
    }
    const media = path.join(P.repo, 'docs', 'site', 'media');
    fs.mkdirSync(media, { recursive: true });
    const film = path.join(media, `${name}.mp4`);
    execFileSync('ffmpeg', ['-loglevel', 'error', '-y', '-i', P.video, '-c:v', 'libx264', '-preset', 'slow', '-crf', '27', '-pix_fmt', 'yuv420p', '-c:a', 'aac', '-b:a', '128k', '-movflags', '+faststart', film], { stdio: 'inherit' });
    const at = sp.film.intro.seconds + (sp.film.posterAt || 30);
    execFileSync('ffmpeg', ['-loglevel', 'error', '-y', '-ss', String(at), '-i', P.video, '-frames:v', '1', '-vf', 'scale=1280:-2', '-q:v', '3', path.join(media, `${name}.jpg`)], { stdio: 'inherit' });
    return console.log(`render: ${film} (${(fs.statSync(film).size / 1e6).toFixed(1)} MB) and its still picture`);
  }
  if (process.argv.includes('--sound')) {
    // A new mix for the video that is there: the pictures stay as they are.
    if (!fs.existsSync(P.video)) {
      console.error(`render: there is no ${P.video} yet; render the film first`);
      process.exit(1);
    }
    const footage = JSON.parse(fs.readFileSync(path.join(P.footage, 'footage.json'), 'utf8'));
    const soundFile = path.join(P.out, 'sound.m4a');
    const pictures = path.join(P.out, 'pictures.mp4');
    if (!voice.mix(voice.soundPlan(sp, footage), soundFile, sp.voices && sp.voices.music)) return console.log('render: nothing to hear');
    execFileSync('ffmpeg', ['-loglevel', 'error', '-y', '-i', P.video, '-an', '-c', 'copy', pictures]);
    execFileSync('ffmpeg', ['-loglevel', 'error', '-y', '-i', pictures, '-i', soundFile, '-c', 'copy', '-movflags', '+faststart', P.video], { stdio: 'inherit' });
    fs.rmSync(pictures);
    return console.log(`render: ${P.video} with a new mix`);
  }
  const browser = await chromium.launch(launchOptions());
  const still = process.argv.indexOf('--still');
  if (still > 0) {
    const { page } = await openFilm(browser);
    for (const t of process.argv[still + 1].split(',')) {
      await page.evaluate(x => window.film.seek(x), Number(t));
      const file = path.join(P.out, `still-${t}.png`);
      await page.screenshot({ path: file });
      console.log(file);
    }
    await browser.close();
    return;
  }

  const { page, duration } = await openFilm(browser);
  await page.context().close();
  const frames = Math.ceil(duration * FPS);
  const jobs = Math.max(1, Math.min(Number(process.env.DEMO_VIDEO_JOBS) || os.cpus().length - 1, 6));
  console.log(`render: ${duration.toFixed(1)} seconds, ${frames} pictures, ${jobs} at a time`);
  const parts = [];
  let drawn = 0;
  const started = Date.now();
  const tick = () => {
    drawn++;
    if (drawn % 300 === 0 || drawn === frames) console.log(`render: ${drawn} of ${frames} (${((Date.now() - started) / 1000).toFixed(0)} s)`);
  };
  const work = [];
  for (let j = 0; j < jobs; j++) {
    const first = Math.floor((frames * j) / jobs);
    const last = Math.floor((frames * (j + 1)) / jobs);
    const file = path.join(P.out, `part-${j}.mp4`);
    parts.push(file);
    work.push(renderPart(browser, first, last, file, tick));
  }
  await Promise.all(work);
  await browser.close();

  const list = path.join(P.out, 'parts.txt');
  fs.writeFileSync(list, parts.map(f => `file '${f}'\n`).join(''));
  // The sound: the narrator and the voices, mixed at their times. Without speech clips the film is silent.
  const footage = JSON.parse(fs.readFileSync(path.join(P.footage, 'footage.json'), 'utf8'));
  const soundFile = path.join(P.out, 'sound.m4a');
  const sound = voice.mix(voice.soundPlan(sp, footage), soundFile, sp.voices && sp.voices.music);
  const inputs = ['-f', 'concat', '-safe', '0', '-i', list, ...(sound ? ['-i', soundFile] : [])];
  execFileSync('ffmpeg', ['-loglevel', 'error', '-y', ...inputs, '-c', 'copy', '-movflags', '+faststart', P.video], { stdio: 'inherit' });
  for (const f of [...parts, list]) fs.rmSync(f);
  console.log(sound ? 'render: with sound' : 'render: silent, because speech clips are missing ("node voices.js" makes them)');
  console.log(`render: ${P.video}`);
}

main().catch(e => {
  console.error(e);
  process.exit(1);
});
