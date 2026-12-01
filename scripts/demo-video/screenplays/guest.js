// The screenplay of the film about guests: a member invites a colleague from another team for one
// meeting, the guest joins with a browser and nothing else, and the member stays in control.
// screenplays/office.js explains the form.

const SESSION = 'weekly';
const TENANT = 'acme';

// Hedy is not in the cast of the shoot: a guest has no key and no account. She exists only in the
// browser of the film.
const cast = {
  ada: { name: 'Ada Lovelace', kind: 'human', role: 'member', voice: true },
  memo: { name: 'Memo', kind: 'agent', role: 'note taker' },
  curator: { name: 'Curator', kind: 'agent', role: 'curator' },
};

const files = {
  'minutes.md': `# Weekly

## Market analysis

- We look at small agencies as our next segment
- Today: Hedy from the research team tells us what she knows
`,
};

const backstory = { sessions: [], pages: [] };

const take = [
  { scene: 'invite', layout: 'tui-shell', kicker: 'Invite', title: 'One link for one meeting.', sub: 'Ada invites a colleague from another team. The link works once, for this meeting, and for a day at most.' },
  { say: 'Sometimes a meeting needs someone from outside the team. An expert for one question, for example.' },
  { join: 'ada' },
  // Memo keeps the minutes, so that the stage has something to show. The film does not show how.
  { run: 'memo', cmd: 'office meeting join weekly' },
  { run: 'memo', cmd: 'office minutes update --file minutes.md' },
  { say: 'Ada creates an invitation link. It works once, and only for this meeting.' },
  { shell: 'ada', cmd: 'office meeting invite --session weekly', keep: true, hold: 1.4 },

  { scene: 'guest', layout: 'browser', kicker: 'Guest', title: 'A browser is enough.', sub: 'Hedy has no account, no key and nothing to install. She gives her name and waits.' },
  { say: 'Hedy needs only a browser. No account, no key, nothing to install.' },
  { browse: 'link' },
  { fill: 'input[name=name]', text: 'Hedy Lamarr', gap: 1.6 },
  { say: 'She gives her name, and waits. Nobody enters without a member.' },
  { click: 'Ask to join', hold: 2.4 },

  { scene: 'admit', layout: 'tui', kicker: 'Control', title: 'Nobody enters without you.', sub: 'Ada sees who waits, checks the name and lets her in.' },
  { say: 'Ada sees who waits, checks the name, and lets her in.' },
  { key: 'a', label: 'A', why: 'Ada looks who waits to join', gap: 1.0, hold: 2.0 },
  { key: 'y', label: 'Y', why: 'Ada lets Hedy in', hold: 1.2 },

  { scene: 'meeting', layout: 'browser-tui', kicker: 'In the meeting', title: 'A participant like everyone else.', sub: 'Hedy types into the meeting and sees what everyone sees. The office client would transcribe her speech too, if she wants that.' },
  { arrive: '/stage/' },
  { say: 'Hedy is in the meeting. Everyone sees that she is a guest.' },
  { say: 'They talk in their usual video call. The office runs next to it.' },
  { voice: 'ada', text: 'Welcome, Hedy. What do you know about small agencies?' },
  { fill: '#say-text', text: 'Small agencies decide fast, and they ask for monthly plans.' },
  { click: 'Send', hold: 1.2 },
  { say: 'She types, and she sees what everyone else sees: the minutes, the transcript, the agents.' },
  { say: 'The page also shows her how to join with the office client. Then her speech becomes text on her own machine, too. She does not have to.' },
  { click: 'Show the command', after: 'speech', gap: -7.0, hold: 2.6 },

  { scene: 'remove', layout: 'stage', kicker: 'Control', title: 'And she leaves when you say so.', sub: 'A guest takes part in one meeting. Ada can remove her at any time, and the access ends with the meeting.' },
  { say: 'A guest takes part in one meeting. And Ada can remove her at any time.' },
  { shell: 'ada', cmd: 'office meeting remove {guest} --session weekly', hold: 1.0 },
  { say: 'Her page stops at once.', after: 'actions' },
  { wait: 1.4 },
];

const film = {
  fps: 30,
  posterAt: 40,
  intro: {
    hookStep: 1.6,
    say: [
      { text: 'An expert from another team should help. For one meeting.' },
      { text: 'Guests in the agentic office. One link, one meeting.' },
      { text: 'This is the weekly of the team Acme. Ada leads it, and Memo keeps the notes. Today Hedy joins as a guest: a colleague from another team, who knows the market that Acme wants to enter.' },
    ],
    hook: ['An expert from another team should help.', 'For one meeting.'],
    name: 'guests',
    tagline: 'One link. One meeting. No account.',
    cast: {
      kicker: 'Who meets whom',
      title: 'The weekly of the team Acme',
      line: 'A member, an agent, and a colleague from another team.',
      people: [
        { name: 'Ada Lovelace', kind: 'human', role: 'member', does: 'Leads the meeting. She invites the guest and lets her in.' },
        { name: 'Memo', kind: 'agent', role: 'note taker', does: 'Keeps the minutes that everyone reads on the stage.' },
        { name: 'Hedy Lamarr', kind: 'guest', role: 'from another team', does: 'Knows the market. Joins for this one meeting, with a browser.' },
      ],
    },
  },
  outro: {
    say: [
      { text: 'One link, one meeting, no account.' },
      { text: 'Invite your next guest with one command.' },
    ],
    claim: ['One link. One meeting.', 'No account.'],
    label: 'Invite a guest',
    command: 'office meeting invite --session weekly',
    link: 'github.com/mrsimpson/agentic-office',
    note: 'Filmed against a real hub. The voices are synthetic, and the people and the agent follow a script.',
  },
  voiceTag: 'video call · transcribed locally',
};

module.exports = { SESSION, TENANT, cast, voices: require('./voices'), files, backstory, take, film };
