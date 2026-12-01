// The screenplay of the demo video: who is in it, what is said and done, and what the film shows.
// shoot.js plays it against a real hub and films it. render.js cuts the film from the footage.
// Change the story here; nothing else holds a line of it.
//
// The take lists its beats in order, without times: lib/schedule.js sets them, so that speech and
// actions follow each other without dead air. The take runs in real time.

const SESSION = 'weekly';
const TENANT = 'acme';

// The cast. "voice" people speak through the ears: the director plays a WAV file into them and a
// stand-in for Whisper returns their lines (see README.md). Agents act through the CLI.
const cast = {
  ada: { name: 'Ada Lovelace', kind: 'human', role: 'tenant admin', voice: true },
  grace: { name: 'Grace Hopper', kind: 'human', voice: true },
  memo: { name: 'Memo', kind: 'agent', role: 'note taker' },
  archie: { name: 'Archie', kind: 'agent', role: 'archivist' },
  curator: { name: 'Curator', kind: 'agent', role: 'curator' },
};

// Files that the commands of the screenplay read. They are written into the working directory.
const files = {
  'minutes-1.md': `# Weekly

## Launch

- The beta runs with 40 teams
`,
  'minutes-2.md': `# Weekly

## Launch

- The beta runs with 40 teams
- Every beta team gets the audit report before launch
- **Decision:** we ship on Friday ([decision 2](../decisions/000002.yaml))

## Actions

- [ ] Grace finishes the audit report by Thursday
`,
  'launch.md': `---
schema: office.document.v1
title: Launch
summary: We ship on Friday. The audit report is the last blocker.
tags: [launch]
sources: [minutes/000002.yaml, decisions/000002.yaml]
status: draft
---
# Launch

We ship on **Friday** ([decision 2](../decisions/000002.yaml)).

## Before we ship

- Grace finishes the audit report by Thursday ([minutes](../minutes/000002.yaml)).
- Every beta team gets the report first, as promised in the [beta program](beta-program.md).
`,
};

// What the team knows before the film starts: one earlier meeting and one wiki page. The director
// creates it before the take, off camera.
const backstory = {
  sessions: [{
    session: 'kickoff',
    lines: [
      ['ada', 'We start the beta with forty teams.'],
      ['ada', 'Every beta team gets an audit report before we launch.'],
    ],
    decisions: [{ title: 'Beta program', text: 'The beta is free for the first forty teams.' }],
    notes: [{ tag: 'beta', text: 'Every beta team gets an audit report before launch.' }],
    minutes: `# Kickoff

## Beta

- We start the beta with 40 teams
- The beta is free for them ([decision 1](../decisions/000001.yaml))
- Every beta team gets an audit report before launch
`,
  }],
  pages: [{
    path: 'documents/beta-program.md',
    text: `---
schema: office.document.v1
title: Beta program
summary: Forty teams, free of charge. Each gets an audit report before launch.
tags: [beta]
sources: [minutes/000001.yaml, decisions/000001.yaml, notes/000001.md]
status: reviewed
---
# Beta program

## What we promised

- The beta is **free** for the first forty teams ([decision 1](../decisions/000001.yaml)).
- Every beta team gets an **audit report before launch** ([note](../notes/000001.md)).

## Where it comes from

The team agreed on this in the [kickoff](../minutes/000001.yaml).
`,
  }],
};

// The take. Kinds of beats:
//   scene   what the film shows from here on: a layout of the windows and a headline. The
//           headline says what the scene is good for; the line below says what happens.
//           "call" names the humans whom a small window shows in their video call: the film
//           draws it, to say that sound and picture stay in the tool that the team uses
//   type    Ada's terminal: type a command at the prompt (run: false only types it)
//   join    start Ada's session view with the ears
//   ears    start the ears of a human without a view (Grace)
//   voice   a human speaks one sentence (it is in the WAV already; the beat is for the film)
//   say     the narrator speaks; only the film hears it
//   shell   an agent types a command into the agent terminal and runs it
//   key     press a key in Ada's session view; "why" says what Ada wants with it
//   browse  open a page in the browser: "stage", "portal" or a path of the portal
//   click   click a link or a tab in the browser (scroll: how far to scroll the new page down)
//   wait    nothing happens; the last beat ends the take
// screenplays/archivist.js adds beats for an agent that "office agent run" starts: a command that
// keeps running (live), an answer to its question (answer), and waiting for the agent (waitFor).
// screenplays/guest.js adds beats for a page with a form: a command whose printed link the browser
// opens (keep, then browse: 'link'), typing into a field (fill), a page that goes on by itself
// (arrive), and a command off camera (run).
const take = [
  { scene: 'join', layout: 'tui', call: ['ada', 'grace'], kicker: 'Meet', title: 'Keep your video call. Add the office.', sub: 'Ada and Grace talk in Zoom, Teams or whatever they use. The office runs next to it and turns what they say into text, on their own machines.' },
  { say: 'Ada and Grace talk in their video call, as always. The office runs next to it.' },
  { type: 'office meeting join weekly --mic', run: false },
  { join: 'ada' },
  { ears: 'grace' },
  { say: 'Ada joins it from her terminal. Her speech becomes text on her own machine. No audio ever leaves it.' },
  { voice: 'ada', text: 'Good morning, everyone.' },
  { voice: 'ada', text: 'Today we decide when we launch.' },
  { voice: 'grace', text: 'Morning, Ada. The beta runs with forty teams now.' },
  { browse: 'stage', gap: 0.2 },

  { scene: 'agents', layout: 'stage', kicker: 'Agents', title: 'Agents sit at the same table.', sub: 'Memo and Archie join like any colleague. They read the same log and follow the same rules.' },
  { say: 'Agents join the same way, with one command. They read the same log and follow the same rules.' },
  { shell: 'memo', cmd: 'office meeting join weekly' },
  { shell: 'archie', cmd: 'office meeting join weekly' },
  { shell: 'memo', cmd: 'office minutes update --file minutes-1.md' },

  { scene: 'archivist', layout: 'stage', kicker: 'Memory', title: 'Nobody has to remember.', sub: 'Ada asks what the team promised. Archie answers from the wiki and names the page, so everyone can check.' },
  { voice: 'ada', text: 'Archie, what did we promise the beta teams?' },
  { shell: 'archie', cmd: 'office hand raise --topic "Beta promise"' },
  { say: 'Archie is the archivist. It answers from the wiki of the team, and it names the page.' },
  { shell: 'archie', cmd: 'office say "Every beta team gets an audit report before launch. See the page Beta program."' },
  { say: 'Every beta team gets an audit report before launch. And there is the page.', gap: 0.7 },
  { shell: 'archie', cmd: 'office stage focus documents/beta-program.md', hold: 0.8 },

  { scene: 'notes', layout: 'stage', kicker: 'Record', title: 'You talk. The record writes itself.', sub: 'Memo turns the talk into minutes, a decision and a task, while the team keeps talking.' },
  { voice: 'grace', text: 'The audit report is the last blocker.' },
  { voice: 'grace', text: 'I can finish it by Thursday.' },
  { voice: 'ada', text: 'Good. Then we ship on Friday.' },
  { say: 'Memo turns the talk into minutes, a decision and a task. The team just keeps talking.' },
  { shell: 'memo', cmd: 'office decision record --session weekly --title "Launch day" "We ship on Friday."' },
  { shell: 'memo', cmd: 'office task create "Finish the audit report" --assignee grace --session weekly' },
  { say: 'Nobody had to write anything down.', gap: 1.4 },
  { shell: 'memo', cmd: 'office minutes update --file minutes-2.md' },
  { say: 'The minutes on the stage show the decision right away.', gap: 0.8 },
  { shell: 'memo', cmd: 'office stage focus minutes', hold: 1.0 },

  { scene: 'off-record', layout: 'tui', kicker: 'Trust', title: 'Speak freely.', sub: 'Ada takes a sentence back with one key. It stays out of every record, so it can never end up in the wiki.' },
  { say: 'Sometimes you say more than you want on record.' },
  { voice: 'ada', text: 'Honestly, I am nervous about Friday.' },
  { key: 'o', label: 'O', why: 'Ada takes her last sentence off the record', gap: 1.9 },
  { say: 'One key takes the sentence back. It stays out of every record, so it can never reach the wiki.', gap: 2.3 },
  { voice: 'ada', text: 'Thanks, everyone.' },

  { scene: 'release', layout: 'tui', kicker: 'Control', title: 'People have the last word.', sub: 'Nothing reaches the rest of the team until a human who was there releases the meeting.' },
  { say: 'People have the last word. Nothing reaches the rest of the team until someone who was there releases the meeting.' },
  { key: 'q', confirm: true },
  { type: 'office meeting end' },
  { type: 'office session release weekly' },
  { browse: 'portal:/s/weekly' },

  { scene: 'portal', layout: 'browser', kicker: 'Portal', title: 'Find it again next week.', sub: 'The minutes, the decisions, the tasks and the transcript of the meeting, in one place.' },
  { say: 'Afterwards, the portal has the whole meeting: minutes, decisions, tasks and the transcript.' },
  { click: 'Decisions and tasks', gap: 2.4, hold: 1.4 },
  { click: 'Transcript', hold: 0.4 },
  { say: 'The sentence that Ada took back is not in it.', after: 'actions' },

  { scene: 'wiki', layout: 'browser-shell', kicker: 'Wiki', title: 'Knowledge that builds up.', sub: 'The curator turns the new records into a page that cites them. The next meeting starts from there.' },
  { say: 'Later, the curator turns the new records into a wiki page that cites them. The next meeting starts from there.' },
  { shell: 'curator', cmd: 'office document create documents/launch.md --file launch.md' },
  { say: 'The page links the decision and the minutes that it comes from.', gap: 1.2 },
  { browse: 'portal:/', after: 'speech', gap: -5.5, hold: 0.6 },
  { click: 'Launch', scroll: 470, hold: 1.6 },
  { wait: 0.6 },
];

// The title cards before and after the take, and the texts of the film that are not in the take.
const film = {
  fps: 30,
  // The second of the take that the still picture of the film shows.
  posterAt: 43,
  intro: {
    // The times of the title cards follow the narrator (lib/voice.js).
    hookStep: 1.6,
    say: [
      { text: 'Meetings produce words. A week later, most of them are gone.' },
      { text: 'This is the agentic office. A headless office for teams of humans and agents.' },
      { text: 'Meet the team Acme in their weekly. Ada and Grace are people. They talk in their usual video call. Memo and Archie are agents. Memo keeps the notes. Archie knows the wiki.' },
    ],
    hook: ['Meetings produce words.', 'A week later, most of them are gone.'],
    name: 'agentic office',
    tagline: 'A headless office for teams of humans and agents.',
    // Who meets whom, before the take starts.
    cast: {
      kicker: 'Who meets whom',
      title: 'The weekly of the team Acme',
      line: 'Two people and two agents meet to decide when to launch.',
      people: [
        { name: 'Ada Lovelace', kind: 'human', role: 'leads the team', does: 'Talks in the video call and runs the meeting.' },
        { name: 'Grace Hopper', kind: 'human', role: 'engineer', does: 'Speaks too. She knows what blocks the launch.' },
        { name: 'Memo', kind: 'agent', role: 'note taker', does: 'Listens and writes the minutes, decisions and tasks.' },
        { name: 'Archie', kind: 'agent', role: 'archivist', does: 'Knows the wiki and answers from it.' },
      ],
    },
  },
  outro: {
    say: [
      { text: 'What your team says becomes what your team knows.' },
      { text: 'Give your coding agent the skill, and let it set up your office.' },
    ],
    claim: ['What your team says', 'becomes what your team knows.'],
    label: 'Give your coding agent the skill',
    command: 'npx skills add mrsimpson/agentic-office --skill office-assistant',
    link: 'github.com/mrsimpson/agentic-office',
    note: 'Filmed against a real hub. The voices are synthetic, and the people and the agents follow a script.',
  },
  voiceTag: 'video call · transcribed locally',
};

module.exports = { SESSION, TENANT, cast, voices: require('./voices'), files, backstory, take, film };
