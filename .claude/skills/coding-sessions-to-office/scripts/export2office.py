#!/usr/bin/env python3
"""Convert a session export (JSON with `entries`: input of the human, previousAssistantOutput) to the import format.

Each entry holds a message of the human and the output of the agent right before it. The output after the last
message is not part of the export. Secrets are masked.
Usage: export2office.py <export.json> "<title>" "<source>" > conversation.json
"""
import json, re, sys

SECRET = re.compile(
    r"(-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----"
    r"|\bsk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}"
    r"|\b(?:opl|ost|cshk)_[A-Za-z0-9_-]{16,}|[?&](?:token|code)=[A-Za-z0-9_-]{12,}"
    r"|(?i:(?:token|secret|password|api[_-]?key)\s*[=:]\s*)\S+)", re.S)


def clean(text):
    return SECRET.sub("[redacted]", text or "").strip()


def main(path, title, source):
    entries = json.load(open(path, encoding="utf-8"))["entries"]
    utts = []
    for e in entries:
        prev = e.get("previousAssistantOutput") or {}
        text = clean(prev.get("text"))
        if text:
            utts.append({"speaker": "claude", "text": text, "time": prev.get("time")})
        text = clean(e.get("input"))
        if text:
            utts.append({"speaker": "oliver", "text": text, "time": e.get("time")})
    json.dump({
        "source": source, "title": title,
        "participants": [{"id": "oliver", "name": "Oliver", "kind": "human"},
                         {"id": "claude", "name": "Claude", "kind": "agent"}],
        "utterances": utts}, sys.stdout, ensure_ascii=False)


main(sys.argv[1], sys.argv[2], sys.argv[3])
