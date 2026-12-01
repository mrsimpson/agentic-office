// What the shoot and the render share: where things are, and how long a spoken sentence takes.
'use strict';

const fs = require('fs');
const os = require('os');
const path = require('path');

// The screenplay to work on: the first argument that is not a flag, or "office".
function screenplayName() {
  const name = process.argv.slice(2).find(a => !a.startsWith('-') && /^[a-z][a-z0-9-]*$/.test(a)) || 'office';
  if (!fs.existsSync(path.join(__dirname, '..', 'screenplays', `${name}.js`))) {
    console.error(`there is no screenplay "${name}"; see scripts/demo-video/screenplays/`);
    process.exit(2);
  }
  return name;
}

function paths(name) {
  const repo = path.resolve(__dirname, '..', '..', '..');
  const bin = path.resolve(process.env.OFFICE_BIN_DIR || path.join(repo, 'bin'));
  const root = path.resolve(process.env.DEMO_VIDEO_DIR || path.join(bin, 'demo-video'));
  const out = path.join(root, name);
  const work = path.join(out, 'work');
  const data = process.env.XDG_DATA_HOME || path.join(os.homedir(), '.local', 'share');
  // The VAD model of the ears: the one of "make models", or the small one that whisper.cpp
  // brings for its own tests. The film needs speech pauses found, not a good transcript.
  const vadModel = [
    process.env.OFFICE_VAD_MODEL,
    path.join(data, 'agentic-office', 'models', 'ggml-silero-v6.2.0.bin'),
    path.join(repo, 'third_party', 'whisper.cpp', 'models', 'ggml-silero-v6.2.0.bin'),
    path.join(repo, 'third_party', 'whisper.cpp', 'models', 'for-tests-silero-v6.2.0-ggml.bin'),
  ].find(f => f && fs.existsSync(f));
  return {
    repo, bin, out, work, vadModel,
    files: path.join(work, 'files'),
    footage: path.join(out, 'footage'),
    video: path.join(root, `${name}.mp4`),
    // Real speech for the voice activity detection. The words do not matter (see lib/wav.js).
    speech: path.join(repo, 'tests', 'e2e', 'testdata', 'german-3-sentences.wav'),
  };
}

// Playwright finds its own browser. DEMO_VIDEO_CHROMIUM names another one.
function launchOptions() {
  const exe = process.env.DEMO_VIDEO_CHROMIUM;
  return exe ? { executablePath: exe, args: ['--no-sandbox'] } : {};
}

module.exports = { paths, launchOptions, screenplayName };
