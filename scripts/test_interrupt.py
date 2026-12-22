"""Kill the sync mid-run, then check that no message is lost or duplicated."""
import os, subprocess, time
from collections import Counter
from common import *
N = 12
Admin().ensure_test_mailbox()
subprocess.run(["docker", "compose", "stop", "mxmail"], cwd=ROOT, capture_output=True, check=True)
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
docker = lambda *a: subprocess.run(["docker", "compose", *a], cwd=ROOT, capture_output=True, check=True)
docker("start", "mxmail")  # its first sync starts at once
m = imap_local(); end = time.time() + 60; n = 0
while n < 3 and time.time() < end:
    n = 0
    for b in ("INBOX", "Junk"):
        n += sum(x in want for x in ids(m, b))
m.logout(); docker("kill", "mxmail")
up, lo = state()
print(f"after kill: {sum(up.values())} at MXRoute, {sum(lo.values())} local")
print("PASS" if 0 < sum(lo.values()) < N else "FAIL", "kill happened mid-run")
print("PASS" if set(up) | {x for x, _ in lo} == set(want) else "FAIL", "no message lost after kill")
docker("start", "mxmail"); end = time.time() + 60
while time.time() < end:
    time.sleep(3); up, lo = state()
    if not up: break
print("PASS" if lo == Counter(want.items()) else "FAIL", "each message local exactly once, right folder")
print("PASS" if not up else "FAIL", "MXRoute emptied")
