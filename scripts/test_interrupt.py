"""Kill the sync mid-run, then check that no message is lost or duplicated."""
import os, subprocess, time
from collections import Counter
from common import *
N, C = 12, "mxmail-sync-kill"
u = imap_up(); want = {}
for i in range(N):
    box = "INBOX.spam" if i % 4 == 3 else "INBOX"
    mid = f"<kill-{time.time_ns()}-{i}@{DOMAIN}>"
    body = os.urandom(75000).hex(); body = "\r\n".join(body[j:j+76] for j in range(0, len(body), 76))
    u.append(box, None, None, f"From: {ADDR}\r\nTo: {ADDR}\r\nSubject: kill test {i}\r\nMessage-ID: {mid}\r\n\r\n{body}\r\n".encode())
    want[mid] = "Junk" if box == "INBOX.spam" else "INBOX"
def state():
    u, m = imap_up(), imap_local()
    up = Counter(x for b in ("INBOX", "INBOX.spam", "Junk") for x in ids(u, b) if x in want)
    lo = Counter((x, b) for b in ("INBOX", "Junk") for x in ids(m, b) if x in want)
    u.logout(); m.logout(); return up, lo
run = ["docker", "compose", "run", "--rm", "-T"]
p = subprocess.Popen(run + ["--name", C, "sync", "--maxbytespersecond", "150000"], cwd=ROOT, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
copied = 0
for line in p.stdout:
    copied += " copied to " in line
    if copied == 4: subprocess.run(["docker", "kill", C], capture_output=True); break
p.stdout.read(); p.wait()
up, lo = state()
print(f"after kill: {sum(up.values())} at MXRoute, {sum(lo.values())} local, exit {p.returncode}")
print("PASS" if 0 < sum(lo.values()) < N else "FAIL", "kill happened mid-run")
print("PASS" if set(up) | {x for x, _ in lo} == set(want) else "FAIL", "no message lost after kill")
r = subprocess.run(run + ["sync"], cwd=ROOT, capture_output=True, text=True)
up, lo = state()
print("PASS" if r.returncode == 0 else "FAIL", "second sync exit", r.returncode)
print("PASS" if lo == Counter(want.items()) else "FAIL", "each message local exactly once, right folder")
print("PASS" if not up else "FAIL", "MXRoute emptied")
