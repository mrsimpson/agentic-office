// Settings that the Astro configuration and the build scripts share.

// GitHub Pages serves the repository at https://<owner>.github.io/<repo>/.
export const origin = "https://mrsimpson.github.io";
// A preview of a pull request lies in a folder of its own: DOCSITE_BASE names its path.
export const base = process.env.DOCSITE_BASE || "/agentic-office";
// Where the demo videos come from. A preview takes them from the published site (DOCSITE_MEDIA),
// so that no preview holds a copy of them.
export const mediaBase = process.env.DOCSITE_MEDIA || base;
export const repository = "https://github.com/mrsimpson/agentic-office";
export const branch = "main";

// The architecture is a section of the site: the output of "arc42 build", placed under this path.
export const architecturePath = "architecture";

// Same version as in the Makefile and in tests/architecture/check.go.
export const arc42 = ["-y", "@doctc/arc42@0.38.0"];

// Files for agents, from docs/site/agent/ to the root of the site. In them, {{site}} stands for the
// address of the site, because agents need absolute links.
export const agentFiles = ["llms.txt", "agent-setup.md", "guest-setup.md"];

// The guides among them: the build checks every command that a guide names. Each must name at
// least this many commands, so that the check cannot pass on a guide that it does not understand.
export const agentGuides = { "agent-setup.md": 10, "guest-setup.md": 3 };

// The sidebar, in the four areas of Diataxis: tutorial, how-to guides, reference and background
// (explanation), then the pages for developers. A string is the slug of a page, {slug, label} a
// page with another label, {label, items} a group. The reference is made at build time. The build
// fails when a page is not named here, or when a name has no page.
const operate = "how-to/operate";
const participate = "how-to/participate";
const agents = "how-to/agents";
export const nav = [
  {
    label: "Start here",
    items: [
      { slug: "videos", label: "Videos" },
      { slug: "how-to/let-an-agent-run-the-office", label: "Let an agent run the office" },
    ],
  },
  { label: "Tutorial", items: ["tutorials/first-meeting-on-one-computer"] },
  {
    label: "How-to guides",
    items: [
      "how-to",
      "how-to/get-the-software",
      {
        label: "Run a hub",
        items: [
          { slug: operate, label: "Overview" },
          `${operate}/first-system-admin`,
          `${operate}/start-the-hub`,
          `${operate}/start-the-hub-as-a-container`,
          `${operate}/signing-key`,
          `${operate}/own-certificate`,
          `${operate}/restart-the-hub`,
          `${operate}/call-the-hub-directly`,
          `${operate}/give-the-fingerprint`,
          `${operate}/create-a-tenant`,
          `${operate}/tenant-look`,
        ],
      },
      {
        label: "Join a meeting",
        items: [
          { slug: participate, label: "Overview" },
          `${participate}/set-up-once`,
          `${participate}/several-hubs`,
          `${participate}/settings-in-files`,
          `${participate}/speech-models`,
          `${participate}/your-words`,
          `${participate}/voice-print`,
          `${participate}/follow-in-the-terminal`,
          `${participate}/speak-in-a-meeting`,
          `${participate}/hear-the-agents`,
          `${participate}/read-the-log`,
          `${participate}/show-the-stage`,
          `${participate}/invite-a-guest`,
          `${participate}/join-as-a-guest`,
          `${participate}/slides`,
          `${participate}/decisions-notes-tasks`,
          `${participate}/documents`,
          `${participate}/local-files`,
          `${participate}/release-a-session`,
          `${participate}/import-a-conversation`,
          `${participate}/record-a-conversation`,
        ],
      },
      {
        label: "Bring in an agent",
        items: [
          { slug: agents, label: "Overview" },
          `${agents}/keys`,
          `${agents}/start-with-the-runner`,
          `${agents}/run-in-a-sandbox`,
          `${agents}/roles`,
          `${agents}/share-with-the-team`,
          `${agents}/run-once`,
          `${agents}/memory-of-the-team`,
          `${agents}/decision-model`,
          `${agents}/forwarding-judge`,
          `${agents}/configuration-file`,
          `${agents}/knowledge-from-outside`,
          `${agents}/tools-only`,
          `${agents}/json-output`,
          `${agents}/in-a-container`,
        ],
      },
      "how-to/troubleshooting",
    ],
  },
  { label: "Reference", items: [{ autogenerate: { directory: "reference" } }] },
  {
    label: "Background",
    items: [
      { slug: "explanation", label: "Overview" },
      "explanation/the-wiki-of-the-team",
      "explanation/three-roles-around-the-wiki",
      "explanation/agent-templates",
      "explanation/methods-behind-the-wiki",
      "explanation/when-the-runner-wakes-the-agent",
      "explanation/what-the-agent-receives",
      "explanation/what-the-sandbox-protects",
    ],
  },
  {
    label: "For developers",
    items: ["developers/build-and-test", "developers/testing", "developers/contributing", "developers/demo-videos"],
  },
];
