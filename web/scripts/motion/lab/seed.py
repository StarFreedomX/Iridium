#!/usr/bin/env python3
"""seed.py <deploy dir> <lane>=<channel id>[:<messages>] ...: real conversations for the lab, on this machine alone.

Each lane is a channel of the throwaway (scripts/test-deploy.sh up <deploy dir>) with five fake agents and the
latest messages of a channel of the instance at SOURCE (~/.local/state/iridium, only read), and
<deploy dir>/real.json gets real words by what is in them (long, table, code ...), for what is said live.
Neither leaves the machine: never put them in the repository.
"""
import collections, json, os, re, shutil, sqlite3, subprocess, sys, time, urllib.error, urllib.request

D = sys.argv[1].rstrip("/")
PICK = {k: (c.split(":")[0], int((c.split(":") + ["300"])[1])) for k, c in (a.split("=", 1) for a in sys.argv[2:])}
SOURCE = os.path.expanduser(os.environ.get("SOURCE", "~/.local/state/iridium"))
ENV = dict(re.findall(r"^(\w+)=(.*)$", open(D + "/env").read(), re.M))
BASE, UNIT = ENV["IRIDIUM_TEST_BASE"], ENV["IRIDIUM_TEST_UNIT"] + ".service"
src = sqlite3.connect(f"file:{SOURCE}/iridium.db?mode=ro", uri=True)


def req(path, body=None, head={}):
    data = None if body is None else json.dumps(body).encode()
    r = urllib.request.Request(BASE + path, data, {"content-type": "application/json", "x-requested-with": "XMLHttpRequest", "origin": BASE.rstrip("/"), **head})
    try:
        with urllib.request.urlopen(r) as x:
            t = x.read().decode()
            return (json.loads(t) if t else {}), x.headers
    except urllib.error.HTTPError as e:
        raise SystemExit(f"{path}: {e.code} {e.read().decode()[:300]}")


head = {"cookie": "; ".join(c.split(";")[0] for c in req("v1/internal/local/login", {"name": "motion"})[1].get_all("set-cookie"))}
me = req("v1/internal/me", head=head)[0]
head.update({"satori-platform": me["app"], "satori-user-id": me["login"]})
name = next(n["name"] for n in req("v1/internal/nodes", head=head)[0] if n["kind"] == "self")

lanes = {}
for k in PICK:
    cwd = f"{D}/work/{k}"
    os.makedirs(cwd, exist_ok=True)
    id = req("v1/channel.create", {"_data": {"agent": "claude", "cwd": f"/@ir/host@{name}{cwd}", "text": "hello"}, "data": {"name": "real " + k}}, head)[0]["id"]
    lanes[k] = {"id": id}
    time.sleep(0.5)
    for nick in ("Beta", "Gamma", "Delta", "Epsilon"):
        req(f"v1/internal/channels/{id}/members", {"agent": "claude", "nick": f"{nick}-{k}{os.getpid() % 1000}"}, head)
time.sleep(2)
for l in lanes.values():
    agents = [m for m in req(f"v1/internal/channels/{l['id']}/members", head=head)[0]["members"] if m.get("session")]
    l["agents"], l["nicks"] = [m["session"] for m in agents], [m.get("shown") or m.get("nick") for m in agents]

subprocess.run(["systemctl", "--user", "stop", UNIT], check=True)
db, links = sqlite3.connect(D + "/state/iridium.db"), set()
link = re.compile(r"\bir:([a-z2-7]{10})\b")
for k, (channel, n) in PICK.items():
    l = lanes[k]
    rows = src.execute("select seq,author,name,kind,text,data,ref,origin,hop,at,edited_at,gone from channel_messages where channel=? order by seq desc limit ?", (channel, n)).fetchall()[::-1]
    # Its agents are the lane's five, in turn; its people the one who looks.
    by = collections.Counter(m[1] for r in rows if (m := re.match(r"(.+/agent:[0-9a-f-]+)$", r[1])))
    to = {a: f"{me['node']}/agent:{l['agents'][i % 5]}" for i, (a, _) in enumerate(by.most_common())}
    to.update({r[1]: me["id"] for r in rows if r[3] == "user" and "/agent:" not in r[1] and r[1]})

    def fix(s):
        for a, b in to.items():
            s = s.replace(a, b)
        return s

    base, shift = rows[0][0] - 1, int(time.time() * 1000) - 3600_000 - rows[-1][9]
    db.execute("delete from channel_messages where channel=?", (l["id"],))
    for r in rows:
        data = r[5]
        if data:
            j = json.loads(data)
            for q in ("quote", "choice"):
                if isinstance(j.get(q), int):
                    j[q] -= base
                    if j[q] < 1:
                        del j[q]
            j.pop("writing", None)
            if isinstance(j.get("work"), dict):
                j["work"].pop("running", None)
            data = json.dumps(j, ensure_ascii=False)
        db.execute("insert into channel_messages(channel,seq,author,name,kind,text,data,ref,origin,hop,at,edited_at,gone) values(?,?,?,?,?,?,?,?,?,?,?,?,?)", (l["id"], r[0] - base, fix(r[1]), r[2], r[3], r[4], fix(data), fix(r[6]), fix(r[7]), r[8], r[9] + shift, r[10], r[11]))
        links |= set(link.findall(r[4]))
    l["n"] = len(rows)
    db.execute("update channel_members set seen=? where channel=?", (len(rows), l["id"]))

picks = collections.defaultdict(list)
for t, kind in src.execute("select text,kind from channel_messages where gone=0 and kind in ('said','user') and channel in (%s)" % ",".join("?" * len(PICK)), [c for c, _ in PICK.values()]):
    if not t.strip() or len(t) >= 9000:
        continue
    has = lambda p: re.search(p, t, re.M)
    of = "user" if kind == "user" else "image" if has(r"!\[[^\]]*\]\(ir:") else "table" if has(r"^\|.*\|$") else "code" if "```" in t else "long" if len(t) > 1200 else "list" if has(r"^- ") else "short" if len(t) < 120 else "mid"
    picks[of].append(t)
    links |= set(link.findall(t))
db.commit()
db.close()
os.makedirs(D + "/state/links", exist_ok=True)
for f in (l + end for l in links for end in ("", ".json")):
    a, b = f"{SOURCE}/links/{f}", f"{D}/state/links/{f}"
    if os.path.exists(a) and not os.path.exists(b):
        (shutil.copytree if os.path.isdir(a) else shutil.copy)(a, b)
subprocess.run(["systemctl", "--user", "start", UNIT], check=True)
json.dump({"channels": lanes, "picks": {k: v[-60:] for k, v in picks.items()}, "node": me["node"], "name": name}, open(D + "/real.json", "w"), ensure_ascii=False)
print({k: (v["n"], v["nicks"]) for k, v in lanes.items()}, {k: len(v) for k, v in picks.items()})
