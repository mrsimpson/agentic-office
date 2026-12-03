// The screenplay of the film about the archivist: how a team brings it into a meeting, and how it
// finds an earlier decision in the wiki. screenplays/office.js explains the form.
//
// The archivist is a team agent that "office agent run" starts with a harness. With Claude Code on
// the computer, a real agent plays it. Without, lib/harness.js stands in (see "harness" below).

const SESSION = 'weekly';
const TENANT = 'acme';

const cast = {
  ada: { name: 'Ada Lovelace', kind: 'human', role: 'tenant admin', voice: true },
  grace: { name: 'Grace Hopper', kind: 'human', voice: true },
  memo: { name: 'Memo', kind: 'agent', role: 'note taker' },
  curator: { name: 'Curator', kind: 'agent', role: 'curator' },
};

// The agent terminal is the main window of this film: it shows the runner at work.
const terminals = { shell: { cols: 84, rows: 20 } };

// What the team decided in earlier meetings, and the pages that the curator made of it.
const backstory = {
  sessions: [{
    session: 'kickoff',
    lines: [['ada', 'We start the beta with forty teams.']],
    decisions: [{ title: 'Beta program', text: 'The beta is free for the first forty teams.' }],
    minutes: `# Kickoff

- We start the beta with 40 teams
- The beta is free for them ([decision 1](../decisions/000001.yaml))
`,
  }, {
    session: 'pricing-review',
    lines: [
      ['ada', 'The beta teams want a price before they commit.'],
      ['ada', 'We take a price per seat, not a flat fee.'],
    ],
    decisions: [{
      title: 'Price after the beta',
      text: 'After the beta, a team pays 12 euros per seat and month.',
      context: 'The beta teams asked for a price before they commit. We compared a flat fee with a price per seat. Small teams would not pay a flat fee.',
      consequences: 'Billing counts the seats of a team once a month. The beta teams hear the price before the launch.',
    }],
    minutes: `# Pricing review

- The beta teams want a price before they commit
- A price per seat, not a flat fee ([decision 2](../decisions/000002.yaml))
`,
  }],
  pages: [{
    path: 'documents/beta-program.md',
    text: `---
schema: office.document.v1
title: Beta program
summary: Forty teams, free of charge during the beta.
tags: [beta]
sources: [minutes/000001.yaml, decisions/000001.yaml]
status: reviewed
---
# Beta program

The beta is **free** for the first forty teams ([decision 1](../decisions/000001.yaml)).
What they pay afterwards is on the page [Pricing](pricing.md).
`,
  }, {
    path: 'documents/pricing.md',
    text: `---
schema: office.document.v1
title: Pricing
summary: Free during the beta. Afterwards 12 euros per seat and month.
tags: [pricing, beta]
sources: [minutes/000002.yaml, decisions/000001.yaml, decisions/000002.yaml]
status: reviewed
---
# Pricing

## During the beta

Free for the first forty teams ([decision 1](../decisions/000001.yaml)). See the
[beta program](beta-program.md).

## After the beta

**12 euros per seat and month** ([decision 2](../decisions/000002.yaml)). The team chose a price
per seat over a flat fee in the [pricing review](../minutes/000002.yaml).
`,
  }],
};

// Who plays the archivist. "model" is a real harness: Claude Code through its ACP adapter, with
// the role of the template and nothing else. "script" is the stand-in for computers without
// Claude Code: its rules react to what the runner tells the agent, and {d.…} quotes the decision
// that decision_list returned. The shoot takes the model when the program "claude" is there;
// DEMO_VIDEO_AGENT=script or =model chooses.
const harness = {
  model: 'npx -y @agentclientprotocol/claude-agent-acp',
  script: 'opencode acp',
  rules: [{
    when: 'did we ever decide',
    steps: [
      { wait: 1.0 },
      { call: 'document_list', args: {} },
      { wait: 0.9 },
      { call: 'document_get', args: { path: 'documents/pricing.md' } },
      { wait: 0.9 },
      { call: 'decision_list', args: {}, pick: { from: 'decisions', match: 'per seat', as: 'd' } },
      { wait: 1.0 },
      { call: 'utterance_say', args: { text: 'You did, in the pricing review. Decision {d.id}: {d.text} The page Pricing has the reasons.' } },
    ],
  }],
};

// Beats that wait ("waitFor") take as long as the agent takes; the beats after them move. A human
// must join after such a beat and speak before the next one, because a WAV cannot wait.
const take = [
  { scene: 'create', layout: 'shell', kicker: 'Team agent', title: 'Give the team a memory.', sub: 'The archivist is a ready-made agent. Ada, the tenant admin, creates it once for the whole team.' },
  { say: 'The archivist is a ready-made agent. Ada creates it once for the whole team, and calls it Archie.' },
  { shell: 'ada', cmd: 'office team-agent templates' },
  { shell: 'ada', cmd: 'office team-agent create archie --template archivist --name Archie', hold: 0.6 },

  { scene: 'file', layout: 'shell', kicker: 'Open', title: 'No black box.', sub: 'Archie is a plain file in the repository of the team. Everyone can see what it is told to do, and change it.' },
  { say: 'Archie is no black box. Its role is a plain file in the repository of the team. Anyone can read it, and change it.' },
  { shell: 'ada', cmd: 'office sync init team' },
  { shell: 'ada', cmd: 'head -n 9 team/agents/archie.protected.yaml', hold: 1.4 },

  { scene: 'start', layout: 'shell', kicker: 'Control', title: 'You decide what an agent may do.', sub: 'Ada starts Archie with a harness of her choice. The runner shows the role once more and asks before the agent joins.' },
  { say: 'Then Ada starts Archie into the meeting. The runner shows the role once more, and asks first.' },
  // The role is long: the terminal of the film shows its first lines and marks what it leaves out.
  { shell: 'ada', cmd: 'office agent run --session weekly --team-agent archie -- {harness}', live: true, fold: { from: '^role:', to: '^allowed tools', keep: 5 } },
  { answer: 'y\n', label: 'Y', why: 'Ada confirms the role of the agent', after: 'speech', gap: 0.2 },
  { waitFor: { output: 'the agent ended its turn' }, timeout: 120, cut: true },

  { scene: 'listen', layout: 'stage-shell', kicker: 'In the meeting', title: 'It stays quiet until it can help.', sub: 'The archivist follows the meeting. The runner wakes it when a speaker stops, not at every word.' },
  { say: 'Archie follows the meeting, and stays quiet until it can help.' },
  { join: 'ada' },
  { ears: 'grace' },
  { browse: 'stage' },
  { voice: 'grace', text: 'A beta customer asks what they pay after the beta.' },
  { scene: 'lookup', when: { output: 'waking the agent' }, layout: 'stage-shell', kicker: 'Lookup', title: 'It looks it up, so nobody has to.', sub: 'The team settled this question months ago. The archivist searches the pages, the minutes and the decisions.' },
  { voice: 'ada', text: 'Archie, did we ever decide that?' },
  { say: 'The team settled that months ago. Archie looks it up in the wiki.' },
  { waitFor: { event: 'utterance.final', who: 'archie' }, timeout: 120, cut: { keep: 2.2 } },

  { scene: 'answer', layout: 'stage-shell', kicker: 'Answer', title: 'An answer you can trust.', sub: 'It quotes the earlier decision and names its source. It adds nothing of its own.' },
  { say: 'It answers with the earlier decision, and names the source. It adds nothing of its own.' },
  { browse: 'portal:/', after: 'speech', gap: 0.8 },

  { scene: 'check', layout: 'browser', kicker: 'Wiki', title: 'Check it yourself.', sub: 'The page cites the decision, and the decision keeps its reasons. Nobody has to take the word of an agent.' },
  { say: 'And nobody has to take the word of an agent. The page cites the decision, and the decision keeps its reasons.' },
  { click: 'Pricing', gap: 1.0, scroll: 430, hold: 0.8 },
  { click: 'decision 2', scroll: 240, hold: 1.6 },
  { say: 'First the page, then the decision behind it.' },
  { wait: 0.6 },
];

const film = {
  fps: 30,
  posterAt: 52,
  intro: {
    hookStep: 1.4,
    say: [
      { text: 'Did we ever decide that? You did. Months ago.' },
      { text: 'Meet the archivist. The memory of your team, right in the meeting.' },
      { text: 'This is the weekly of the team Acme. Ada and Grace are people. Ada brings along Archie, an agent that knows what the team decided before.' },
    ],
    hook: ['“Did we ever decide that?”', 'You did. Months ago.'],
    name: 'the archivist',
    tagline: 'The memory of your team, in the meeting.',
    cast: {
      kicker: 'Who meets whom',
      title: 'The weekly of the team Acme',
      line: 'Two people meet. One of them brings an agent that knows what the team decided before.',
      people: [
        { name: 'Ada Lovelace', kind: 'human', role: 'tenant admin', does: 'Creates the archivist and starts it into the meeting.' },
        { name: 'Grace Hopper', kind: 'human', role: 'engineer', does: 'Brings a question from a customer.' },
        { name: 'Archie', kind: 'agent', role: 'archivist', does: 'Reads the wiki of the team and answers from it.' },
      ],
    },
  },
  outro: {
    say: [
      { text: 'Your team decided it once. Archie remembers.' },
      { text: 'Create it from the template, and bring it to your next meeting.' },
    ],
    claim: ['Your team decided it once.', 'Archie remembers.'],
    label: 'Bring it to your team',
    command: 'office team-agent create archie --template archivist',
    link: 'github.com/mrsimpson/agentic-office',
    note: {
      model: 'Filmed against a real hub. The archivist is a real agent: Claude Code with the role of the template. The voices are synthetic, and the people follow a script.',
      script: 'Filmed against a real hub. Every tool call is real. The voices are synthetic, and the people and the agent follow a script.',
    },
  },
  voiceTag: 'voice · transcribed locally',
};

module.exports = { SESSION, TENANT, cast, voices: require('./voices'), terminals, backstory, harness, take, film };
