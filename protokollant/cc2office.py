#!/usr/bin/env python3
"""Convert a Claude Code transcript (JSONL) to the import format of the office.

Only the text of Oliver and Claude is kept. Tool calls, tool results and thinking are dropped.
Secrets are masked. Usage: cc2office.py <transcript.jsonl> > conversation.json
"""
import json, re, sys

SECRET = re.compile(
    r"(-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----"
    r"|sk-[A-Za-z0-9_-]{20,}|gh[pousr]_[A-Za-z0-9]{30,}|AKIA[0-9A-Z]{16}"
    r"|(?i:(?:token|secret|password|api[_-]?key)\s*[=:]\s*)\S+)", re.S)
SKIP_PREFIX = ("<system-reminder", "<command-", "<local-command", "<task-notification")


def clean(text):
    return SECRET.sub("[redacted]", text).strip()


def main(path):
    utts, title, start = [], None, None
    for line in open(path, encoding="utf-8"):
        d = json.loads(line)
        t = d.get("type")
        if t == "ai-title":
            title = d.get("aiTitle") or title
        if t not in ("user", "assistant") or d.get("isSidechain"):
            continue
        content = d["message"]["content"]
        if isinstance(content, str):
            blocks = [content] if t == "user" else []
        else:
            blocks = [b["text"] for b in content if b.get("type") == "text"]
        for text in blocks:
            text = clean(text)
            if not text or text.startswith(SKIP_PREFIX):
                continue
            start = start or d.get("sessionId")
            utts.append({"speaker": "oliver" if t == "user" else "claude",
                         "text": text, "time": d.get("timestamp")})
    json.dump({
        "source": "Claude Code session " + (start or path),
        "title": title or "Pair programming session",
        "participants": [{"id": "oliver", "name": "Oliver", "kind": "human"},
                         {"id": "claude", "name": "Claude", "kind": "agent"}],
        "utterances": utts}, sys.stdout, ensure_ascii=False)


main(sys.argv[1])
