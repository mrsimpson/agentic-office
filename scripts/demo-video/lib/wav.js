// The voices of the humans. The ears take a WAV file instead of a microphone. For each human we
// build one WAV that is silent, except where the screenplay has a sentence: there it holds the
// speech clip of the sentence (lib/voice.js) or, in a film without sound, real speech of the right
// length from a test file. The voice activity detection of the ears finds each stretch, and
// the stand-in for Whisper (office-fakewhisper) returns the sentence of the screenplay for it.
// So the words in the WAV do not matter; its timing does.
'use strict';

const fs = require('fs');
const path = require('path');
const { execFileSync } = require('child_process');

const RATE = 16000;

// A sound file as 16-bit mono samples.
function decode(file) {
  const raw = execFileSync('ffmpeg', ['-loglevel', 'error', '-i', file, '-ar', String(RATE), '-ac', '1', '-f', 's16le', '-'], { maxBuffer: 64 << 20 });
  return new Int16Array(raw.buffer.slice(raw.byteOffset, raw.byteOffset + (raw.length & ~1)));
}

// The speech of the source file without its pauses, as 16-bit mono samples.
function speechSamples(file) {
  const raw = execFileSync('ffmpeg', [
    '-loglevel', 'error', '-i', file,
    '-af', 'silenceremove=stop_periods=-1:stop_duration=0.15:stop_threshold=-38dB',
    '-ar', String(RATE), '-ac', '1', '-f', 's16le', '-',
  ], { maxBuffer: 64 << 20 });
  return new Int16Array(raw.buffer, raw.byteOffset, raw.length >> 1);
}

function writeWav(file, samples) {
  const data = Buffer.from(samples.buffer, samples.byteOffset, samples.length * 2);
  const h = Buffer.alloc(44);
  h.write('RIFF', 0);
  h.writeUInt32LE(36 + data.length, 4);
  h.write('WAVEfmt ', 8);
  h.writeUInt32LE(16, 16);
  h.writeUInt16LE(1, 20);
  h.writeUInt16LE(1, 22);
  h.writeUInt32LE(RATE, 24);
  h.writeUInt32LE(RATE * 2, 28);
  h.writeUInt16LE(2, 32);
  h.writeUInt16LE(16, 34);
  h.write('data', 36);
  h.writeUInt32LE(data.length, 40);
  fs.writeFileSync(file, Buffer.concat([h, data]));
}

// voices: [{who, text, at, dur}] in the time of the take. joinAt: when each human starts the
// ears. Writes <who>.wav and <who>.txt (the lines for the stand-in) and returns the WAV paths.
function buildVoiceWavs({ voices, joinAt, latency, takeEnd, dir, speech, pause = 0.9 }) {
  const src = speechSamples(speech);
  const wavs = {};
  for (const who of Object.keys(joinAt)) {
    const lines = voices.filter(v => v.who === who);
    const start = joinAt[who] + (typeof latency === 'function' ? latency(who) : latency);
    const out = new Int16Array(Math.ceil((takeEnd - start + 2) * RATE));
    let from = 0;
    let lastEnd = -Infinity;
    for (const v of lines) {
      // The ears end a sentence after 500 ms of silence. With less, two sentences become one.
      if (v.at - lastEnd < pause) throw new Error(`"${v.text}" starts ${(v.at - lastEnd).toFixed(2)} s after the sentence before it; ${who} needs a pause of ${pause} s`);
      lastEnd = v.at + v.dur;
      const at0 = Math.floor((v.at - start) * RATE);
      if (v.file) {
        // The speech clip of the sentence: the ears hear what the film plays.
        const clip = decode(v.file);
        if (at0 < RATE / 2) throw new Error(`"${v.text}" comes too soon after ${who} joins`);
        out.set(clip.subarray(0, Math.max(0, Math.min(clip.length, out.length - at0))), at0);
        continue;
      }
      const n = Math.floor(v.dur * RATE);
      if (n > src.length) throw new Error(`"${v.text}" is longer than the speech of ${speech}`);
      if (from + n > src.length) from = 0;
      const at = Math.floor((v.at - start) * RATE);
      if (at < RATE / 2) throw new Error(`"${v.text}" comes too soon after ${who} joins`);
      const fade = RATE / 50;
      for (let i = 0; i < n; i++) {
        const gain = Math.min(1, i / fade, (n - 1 - i) / fade);
        out[at + i] = Math.round(src[from + i] * gain);
      }
      from += n;
    }
    wavs[who] = path.join(dir, `${who}.wav`);
    writeWav(wavs[who], out);
    fs.writeFileSync(path.join(dir, `${who}.txt`), lines.map(v => v.text).join('\n') + '\n');
  }
  return wavs;
}

module.exports = { buildVoiceWavs };
