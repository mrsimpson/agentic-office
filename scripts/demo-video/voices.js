// Makes the speech clips of the films with ElevenLabs: one MP3 file per sentence in voices/.
// It makes only the clips that are missing, so run it again after a change of a text.
//
//   ELEVENLABS_API_KEY=... node voices.js            every film
//   ELEVENLABS_API_KEY=... node voices.js archivist  one film
//   node voices.js --list                            what is there and what is missing; calls nobody
//
// The key needs the permission "Text to Speech" and nothing else. Without ELEVENLABS_API_KEY the
// call goes out without a key: that works where a network proxy adds it.
'use strict';

const fs = require('fs');
const path = require('path');
const { execFileSync } = require('child_process');
const { DIR, lines, seconds } = require('./lib/voice');

const names = process.argv.slice(2).filter(a => !a.startsWith('-'));
const films = names.length ? names : fs.readdirSync(path.join(__dirname, 'screenplays')).map(f => f.replace(/\.js$/, '')).filter(f => f !== 'voices');
const listOnly = process.argv.includes('--list');

fs.mkdirSync(DIR, { recursive: true });
let made = 0;
let missing = 0;
let chars = 0;
for (const film of films) {
  const sp = require(`./screenplays/${film}`);
  for (const l of lines(sp)) {
    if (fs.existsSync(l.file)) {
      if (listOnly) console.log(`${film}  ${seconds(l.file).toFixed(1).padStart(5)} s  ${l.role.padEnd(8)}  ${l.text}`);
      continue;
    }
    missing++;
    chars += l.text.length;
    if (listOnly) {
      console.log(`${film}  missing  ${l.role.padEnd(8)}  ${l.text}`);
      continue;
    }
    const body = JSON.stringify({ text: l.text, model_id: sp.voices.model, voice_settings: { stability: 0.5, similarity_boost: 0.75 } });
    const tmp = `${l.file}.part`;
    const code = execFileSync('curl', [
      '-sS', '-m', '120', '-o', tmp, '-w', '%{http_code}', '-X', 'POST',
      `https://api.elevenlabs.io/v1/text-to-speech/${l.voice.id}?output_format=mp3_44100_128`,
      '-H', `xi-api-key: ${process.env.ELEVENLABS_API_KEY || 'proxy-injected'}`,
      '-H', 'Content-Type: application/json', '-d', body,
    ]).toString();
    if (code !== '200') {
      const answer = fs.readFileSync(tmp, 'utf8').slice(0, 600);
      fs.rmSync(tmp);
      console.error(`voices: ElevenLabs answered ${code} for "${l.text}":\n${answer}`);
      process.exit(1);
    }
    fs.renameSync(tmp, l.file);
    made++;
    console.log(`voices: ${l.role} (${l.voice.name}), ${seconds(l.file).toFixed(1)} s: ${l.text}`);
  }
}
if (listOnly) console.log(`voices: ${missing} clips are missing (${chars} characters)`);
else console.log(`voices: made ${made} clips in ${DIR}`);
