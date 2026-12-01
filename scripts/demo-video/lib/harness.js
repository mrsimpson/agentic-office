#!/usr/bin/env node
// A stand-in for an agent harness (Claude Code, opencode, Kiro) in the film. "office agent run"
// starts it and speaks the Agent Client Protocol (ACP) with it, as with a real harness. It has no
// model: a script (the file in DEMO_HARNESS_SCRIPT) says what it does when the runner wakes it.
// Every tool call is a real call of the office tools that the runner hands over, and what the
// agent says can quote what the tools returned.
//
// The script is a JSON list of rules: {"when": "<regular expression>", "steps": [...]}. A rule
// runs once, at the first prompt of the runner that matches. The steps:
//   {"call": "decision_list", "args": {...}}                  call an office tool
//   {"call": ..., "pick": {"from": "decisions", "match": "seat", "as": "d"}}
//                                                             keep the entry of a list in the
//                                                             result that matches, as {d.field}
//   {"wait": 1.5}                                             think for some seconds
// Texts in "args" may quote kept entries: "Decision {d.id}: {d.text}".
'use strict';

const fs = require('fs');
const readline = require('readline');
const { spawn } = require('child_process');

const rules = JSON.parse(fs.readFileSync(process.env.DEMO_HARNESS_SCRIPT, 'utf8'));
const recordFile = process.env.DEMO_HARNESS_RECORD;
const record = v => recordFile && fs.appendFileSync(recordFile, JSON.stringify(v) + '\n');
const sleep = s => new Promise(r => setTimeout(r, s * 1000));

// --- JSON-RPC over lines, towards the runner (ACP) and towards the office tools (MCP) ----------

function peer(input, output, onRequest) {
  let next = 0;
  const waiting = new Map();
  const send = m => output.write(JSON.stringify({ jsonrpc: '2.0', ...m }) + '\n');
  readline.createInterface({ input }).on('line', line => {
    let m;
    try { m = JSON.parse(line); } catch (e) { return; }
    if (m.method && m.id !== undefined) {
      Promise.resolve(onRequest(m.method, m.params || {}))
        .then(result => send({ id: m.id, result }))
        .catch(e => send({ id: m.id, error: { code: -32603, message: String(e.message || e) } }));
    } else if (m.id !== undefined && waiting.has(m.id)) {
      const { resolve, reject } = waiting.get(m.id);
      waiting.delete(m.id);
      if (m.error) reject(new Error(m.error.message));
      else resolve(m.result);
    }
  });
  return {
    notify: (method, params) => send({ method, params }),
    request: (method, params) => new Promise((resolve, reject) => {
      const id = `demo-${++next}`;
      waiting.set(id, { resolve, reject });
      send({ id, method, params });
    }),
  };
}

let tools = null; // the MCP client for the office tools
let sessionId = 'demo-session';
const kept = {}; // entries that "pick" kept
let busy = Promise.resolve();

const quote = text => text.replace(/\{(\w+)\.(\w+)\}/g, (all, name, field) => (kept[name] && kept[name][field] !== undefined ? String(kept[name][field]) : all));
function quoteAll(v) {
  if (typeof v === 'string') return quote(v);
  if (v && typeof v === 'object') return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, quoteAll(x)]));
  return v;
}

async function callTool(name, args) {
  const toolCallId = `call-${Date.now()}`;
  const title = `mcp__office__${name}`;
  acp.notify('session/update', { sessionId, update: { sessionUpdate: 'tool_call', toolCallId, title, kind: 'other', status: 'pending', rawInput: args } });
  const answer = await acp.request('session/request_permission', {
    sessionId,
    toolCall: { toolCallId, title, kind: 'other', rawInput: args },
    options: [{ optionId: 'allow', name: 'Allow once', kind: 'allow_once' }, { optionId: 'reject', name: 'Reject', kind: 'reject_once' }],
  });
  let result = null;
  const allowed = answer && answer.outcome && answer.outcome.optionId === 'allow';
  if (allowed) {
    const r = await tools.request('tools/call', { name, arguments: args });
    const text = r.content && r.content[0] ? r.content[0].text : '';
    record({ call: name, args, error: Boolean(r.isError), text });
    try { result = r.structuredContent || JSON.parse(text); } catch (e) { result = text; }
  } else {
    record({ call: name, args, rejected: true });
  }
  acp.notify('session/update', { sessionId, update: { sessionUpdate: 'tool_call_update', toolCallId, status: allowed ? 'completed' : 'failed' } });
  return result;
}

async function run(steps) {
  for (const step of steps) {
    if (step.wait) await sleep(step.wait);
    if (!step.call) continue;
    const result = await callTool(step.call, quoteAll(step.args || {}));
    if (step.pick && result) {
      const list = result[step.pick.from] || [];
      const re = new RegExp(step.pick.match, 'i');
      const hit = list.find(e => re.test(JSON.stringify(e)));
      if (hit) kept[step.pick.as] = hit;
      record({ pick: step.pick, found: hit || null });
    }
  }
}

const acp = peer(process.stdin, process.stdout, async (method, params) => {
  if (method === 'initialize') {
    return { protocolVersion: 1, agentCapabilities: {}, agentInfo: { name: 'demo-harness', version: '1' }, authMethods: [] };
  }
  if (method === 'session/new') {
    const s = (params.mcpServers || [])[0];
    if (s) {
      const env = { ...process.env };
      for (const e of s.env || []) env[e.name] = e.value;
      const child = spawn(s.command, s.args || [], { env, stdio: ['pipe', 'pipe', 'inherit'] });
      tools = peer(child.stdout, child.stdin, async () => ({}));
      await tools.request('initialize', { protocolVersion: '2025-03-26', capabilities: {}, clientInfo: { name: 'demo-harness', version: '1' } });
      tools.notify('notifications/initialized', {});
    }
    return { sessionId };
  }
  if (method === 'session/prompt') {
    const text = (params.prompt || []).filter(b => b.type === 'text').map(b => b.text).join('');
    record({ prompt: text });
    // One prompt after the other, like a model that works in turns.
    const turn = busy.then(async () => {
      for (const rule of rules) {
        if (rule.done || !new RegExp(rule.when, 'i').test(text)) continue;
        rule.done = true;
        await run(rule.steps);
      }
    });
    busy = turn.catch(() => {});
    await turn;
    return { stopReason: 'end_turn' };
  }
  throw new Error(`method not found: ${method}`);
});

process.stdin.on('end', () => process.exit(0));
