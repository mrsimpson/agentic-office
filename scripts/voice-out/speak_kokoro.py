#!/usr/bin/env python3
"""Sample speech program for the office client: German Kokoro voice "Martin" (ONNX).

The client starts it for every sentence (key speak.command): the text arrives on stdin and
the voice name in OFFICE_SPEAK_VOICE. The program speaks, ends when it has finished, and may
be killed at any time.

Loading the model takes seconds, so the first call starts a small background process (the
daemon) that keeps the model loaded. The next sentences start in well under a second. The
daemon listens on a socket that only your user can reach, and ends after KOKORO_IDLE_MINUTES
(default 30) without a request. The client kills the process group of this program; the
daemon runs in its own session and survives that.

  speak_kokoro.py --stop             end the daemon by hand
  OFFICE_SPEAK_OUT=FILE              write a WAV file instead of playing it (for a test)
  OFFICE_KOKORO_HOME=DIR             where setup-kokoro.sh put the model (default below)

Set up with setup-kokoro.sh first. The how-to "Hear the agents" explains both.
"""
import json
import os
import signal
import socket
import subprocess
import sys
import time

HOME = os.environ.get("OFFICE_KOKORO_HOME") or os.path.expanduser("~/.local/share/office-speak-kokoro")
SOCK = os.path.join(HOME, "daemon.sock")
PIDFILE = os.path.join(HOME, "daemon.pid")
LOG = os.path.join(HOME, "daemon.log")
DEFAULT_VOICE = "martin"  # the only voice in the voice file of this model
SPEED = float(os.environ.get("KOKORO_ONNX_SPEED", "1.125"))
IDLE_SECONDS = float(os.environ.get("KOKORO_IDLE_MINUTES", "30")) * 60


def connect():
    s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    s.connect(SOCK)
    return s


def ensure_daemon():
    """Return a connection to the daemon. Start the daemon if it does not run."""
    try:
        return connect()
    except OSError:
        pass
    python = os.path.join(HOME, ".venv", "bin", "python")  # the packages of the model live there
    if not (os.path.exists(os.path.join(HOME, "kokoro-martin.onnx")) and os.path.exists(python)):
        raise SystemExit("speak_kokoro: no model in %s; run setup-kokoro.sh first" % HOME)
    with open(LOG, "ab") as log:
        subprocess.Popen(
            [python, os.path.realpath(__file__), "--daemon"],
            stdin=subprocess.DEVNULL, stdout=log, stderr=log,
            start_new_session=True,  # outlives the kill of the client's process group
        )
    deadline = time.time() + 60
    while time.time() < deadline:
        try:
            return connect()
        except OSError:
            time.sleep(0.1)
    raise SystemExit("speak_kokoro: the daemon did not start, see " + LOG)


def speak() -> int:
    text = sys.stdin.read().replace("\n", " ").strip()
    if not text:
        return 0
    voice = os.environ.get("OFFICE_SPEAK_VOICE") or DEFAULT_VOICE
    conn = ensure_daemon()
    conn.sendall(json.dumps({"text": text, "voice": voice}).encode() + b"\n")
    conn.shutdown(socket.SHUT_WR)
    wav = b""
    while chunk := conn.recv(1 << 16):
        wav += chunk
    if not wav.startswith(b"RIFF"):
        sys.stderr.write("speak_kokoro: " + wav.decode(errors="replace") + "\n")
        return 1
    out = os.environ.get("OFFICE_SPEAK_OUT")
    if out:
        with open(out, "wb") as f:
            f.write(wav)
        return 0
    if sys.platform == "darwin":
        player = ["ffplay", "-nodisp", "-autoexit", "-loglevel", "quiet", "-i", "-"]
    else:
        player = ["aplay", "-q"]
    p = subprocess.Popen(player, stdin=subprocess.PIPE)
    p.communicate(wav)
    return p.returncode


def daemon() -> int:
    import io
    import wave

    import numpy as np
    import onnxruntime as ort
    from kokoro_onnx import Kokoro

    sys.path.insert(0, HOME)
    from tts_normalizer import normalize_tts_text  # German numbers, dates, units, abbreviations

    try:  # another daemon answers: leave it alone
        connect().close()
        return 0
    except OSError:
        pass
    try:
        os.unlink(SOCK)  # a stale socket
    except FileNotFoundError:
        pass

    options = ort.SessionOptions()
    options.intra_op_num_threads = 4
    session = ort.InferenceSession(
        os.path.join(HOME, "kokoro-martin.onnx"),
        sess_options=options,
        providers=["CPUExecutionProvider"],
    )
    tts = Kokoro.from_session(session, os.path.join(HOME, "voices-martin.npz"))
    tts.create("Hallo.", voice=DEFAULT_VOICE, speed=SPEED, lang="de")  # warm up

    os.umask(0o077)  # the socket is for this user only
    srv = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    srv.bind(SOCK)
    srv.listen(4)
    srv.settimeout(IDLE_SECONDS)
    with open(PIDFILE, "w") as f:
        f.write(str(os.getpid()))
    print("daemon ready", flush=True)
    try:
        while True:
            try:
                conn, _ = srv.accept()
            except socket.timeout:
                print("idle, ending", flush=True)
                return 0
            with conn:
                try:
                    data = b""
                    while chunk := conn.recv(1 << 16):
                        data += chunk
                    req = json.loads(data)
                    samples, rate = tts.create(
                        normalize_tts_text(req["text"]),
                        voice=req.get("voice") or DEFAULT_VOICE,
                        speed=SPEED,
                        lang="de",
                    )
                    pcm = (np.clip(samples, -1.0, 1.0) * 32767).astype("<i2").tobytes()
                    buf = io.BytesIO()
                    with wave.open(buf, "wb") as w:
                        w.setnchannels(1)
                        w.setsampwidth(2)
                        w.setframerate(rate)
                        w.writeframes(pcm)
                    conn.sendall(buf.getvalue())
                except BrokenPipeError:
                    pass  # the client was killed while the daemon made the sound
                except Exception as e:  # tell the client, keep the daemon alive
                    print("error:", repr(e), flush=True)
                    try:
                        conn.sendall(str(e).encode())
                    except OSError:
                        pass
    finally:
        for path in (SOCK, PIDFILE):
            try:
                os.unlink(path)
            except FileNotFoundError:
                pass


def stop() -> int:
    try:
        with open(PIDFILE) as f:
            os.kill(int(f.read()), signal.SIGTERM)
        print("stopped")
    except (FileNotFoundError, ProcessLookupError, ValueError):
        print("not running")
    for path in (SOCK, PIDFILE):
        try:
            os.unlink(path)
        except FileNotFoundError:
            pass
    return 0


if __name__ == "__main__":
    if "--daemon" in sys.argv:
        sys.exit(daemon())
    if "--stop" in sys.argv:
        sys.exit(stop())
    sys.exit(speak())
