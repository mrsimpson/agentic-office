// The sound of a film: the narrator and the voices of the humans, as speech clips.
// A clip is an MP3 file in voices/, named after its voice and its text, so a changed sentence
// gets a new clip and an unchanged one is never made twice. voices.js makes the clips with
// ElevenLabs. The shoot and the render only read them: without clips, the film is silent.
'use strict';

const fs = require('fs');
const path = require('path');
const crypto = require('crypto');
const { execFileSync } = require('child_process');

const DIR = path.join(__dirname, '..', 'voices');

// Every sentence that a film speaks: {role, text, voice, file}. role is "narrator" or a human.
function lines(sp) {
  const out = [];
  const add = (role, text) => {
    const voice = sp.voices && sp.voices[role];
    if (!voice) throw new Error(`the screenplay has no voice for ${role}`);
    const hash = crypto.createHash('sha1').update(`${sp.voices.model}\n${voice.id}\n${text}`).digest('hex').slice(0, 12);
    out.push({ role, text, voice, file: path.join(DIR, `${role}-${hash}.mp3`) });
  };
  for (const s of sp.film.intro.say || []) add('narrator', s.text);
  for (const b of sp.take) {
    if (b.say) add('narrator', b.say);
    if (b.voice) add(b.voice, b.text);
  }
  for (const s of sp.film.outro.say || []) add('narrator', s.text);
  return out;
}

const seconds = file => Number(execFileSync('ffprobe', ['-v', 'error', '-show_entries', 'format=duration', '-of', 'csv=p=0', file]).toString().trim());

// A guess for a sentence without a clip, on the long side, so that a plan made without clips
// still holds with them.
const guess = text => Math.max(1.2, 0.5 + 0.075 * text.length);

// The clip of a sentence: {file, seconds, real}. Without a clip, file is null and seconds a guess.
function clipOf(sp, role, text) {
  if (!sp.voices) return { file: null, seconds: guess(text), real: false };
  const line = lines(sp).find(l => l.role === role && l.text === text);
  if (line && fs.existsSync(line.file)) return { file: line.file, seconds: seconds(line.file), real: true };
  return { file: null, seconds: guess(text), real: false };
}

// Sets the times of the title cards, so that they follow the narrator: each line starts when the
// one before has ended, the name of the film appears with the second line of the intro and the
// people with the third, and a card ends shortly after its last word.
function timeTitles(sp) {
  const len = text => clipOf(sp, 'narrator', text).seconds;
  const intro = sp.film.intro;
  let t = 0.4;
  (intro.say || []).forEach((s, i) => {
    if (i === 1) intro.brandAt = t - 0.3;
    if (i === 2) {
      intro.castAt = t - 0.3;
      intro.castStep = Math.max(0.4, (len(s.text) - 3.2) / Math.max(1, intro.cast.people.length - 1));
    }
    s.at = Math.round(t * 100) / 100;
    t += len(s.text) + 0.45;
  });
  if ((intro.say || []).length) intro.seconds = Math.round((t + 0.5) * 10) / 10;
  const outro = sp.film.outro;
  t = 0.5;
  (outro.say || []).forEach((s, i) => {
    if (i === 1) outro.ctaAt = t - 0.3;
    s.at = Math.round(t * 100) / 100;
    t += len(s.text) + 0.5;
  });
  if ((outro.say || []).length) outro.seconds = Math.round((t + 1.6) * 10) / 10;
  return sp;
}

// True when every sentence of the film has its clip.
const complete = sp => Boolean(sp.voices) && lines(sp).every(l => fs.existsSync(l.file));

// When the film speaks what: [{t, role, text, file, seconds}] in the time of the film, with the cuts
// of the footage taken out (as film/film.js does for the pictures). Sentences without a clip are
// left out.
function soundPlan(sp, footage) {
  const cuts = footage.cuts || [];
  const move = t => {
    let out = t;
    for (const c of cuts) {
      if (t >= c.to) out -= c.to - c.from;
      else if (t > c.from) out -= t - c.from;
    }
    return out;
  };
  const intro = sp.film.intro.seconds;
  const take = move(footage.duration);
  const plan = [];
  const add = (t, role, text) => {
    const c = clipOf(sp, role, text);
    if (c.real) plan.push({ t, role, text, file: c.file, seconds: c.seconds });
  };
  for (const s of sp.film.intro.say || []) add(s.at, 'narrator', s.text);
  for (const n of footage.narration || []) add(intro + move(n.t), 'narrator', n.text);
  for (const v of footage.voices || []) add(intro + move(v.t), v.who, v.text);
  for (const s of sp.film.outro.say || []) add(intro + take + s.at, 'narrator', s.text);
  return { plan: plan.sort((a, b) => a.t - b.t), duration: intro + take + sp.film.outro.seconds };
}

// Mixes the clips of a plan into one sound file as long as the film, over the music of the
// screenplay if it has one. The music plays for the whole film, fades in and out, and steps back
// while someone speaks (a compressor that listens to the speech). Returns false when there is
// nothing to hear.
function mix({ plan, duration }, file, music) {
  const bed = music && fs.existsSync(path.join(__dirname, '..', music.file)) ? path.join(__dirname, '..', music.file) : null;
  if (!plan.length && !bed) return false;
  const D = duration.toFixed(3);
  const args = ['-loglevel', 'error', '-y'];
  for (const p of plan) args.push('-i', p.file);
  if (bed) args.push('-stream_loop', '-1', '-i', bed);
  const chains = plan.map((p, i) => `[${i}:a]aresample=48000,aformat=channel_layouts=stereo,volume=${p.role === 'narrator' ? 1.0 : 0.9},adelay=${Math.round(p.t * 1000)}:all=1[a${i}]`);
  // The speech as one track: silence as long as the film, with every clip at its time.
  chains.push(`anullsrc=r=48000:cl=stereo,atrim=0:${D}[base]`);
  chains.push(`[base]${plan.map((p, i) => `[a${i}]`).join('')}amix=inputs=${plan.length + 1}:normalize=0,atrim=0:${D}[speech]`);
  if (bed) {
    const out = Math.max(0, duration - music.fadeOut).toFixed(3);
    chains.push('[speech]asplit=2[say][key]');
    chains.push(`[${plan.length}:a]aresample=48000,aformat=channel_layouts=stereo,atrim=0:${D},volume=${music.level},afade=t=in:d=${music.fadeIn},afade=t=out:st=${out}:d=${music.fadeOut}[bed]`);
    chains.push(`[bed][key]sidechaincompress=threshold=${music.duck.threshold}:ratio=${music.duck.ratio}:attack=${music.duck.attack}:release=${music.duck.release}[under]`);
    chains.push(`[say][under]amix=inputs=2:normalize=0,atrim=0:${D}[out]`);
  } else {
    chains.push('[speech]anull[out]');
  }
  execFileSync('ffmpeg', [...args, '-filter_complex', chains.join(';'), '-map', '[out]', '-c:a', 'aac', '-b:a', '192k', file], { stdio: 'inherit' });
  return true;
}

module.exports = { DIR, lines, clipOf, complete, seconds, soundPlan, mix, timeTitles };
