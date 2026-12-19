"""Run a composite action's bash steps against a local checkout, as GitHub would.

usage: run-steps.py <action.yml> <workdir> <outdir> key=value...

Keys: inputs by name (input names are kept as they are), plus the context the steps read: ref,
before, sha, base_ref, event, token (the github-token), crates-token. Steps that `uses:` another
action and the helper's build step are skipped (the caller puts the built helper at
$RUNNER_TEMP/release-flow). A step whose `if` is false is skipped, and the first failing step ends
the run, as in GitHub. Writes rc, outputs (the action's outputs), log (the stubs' argv) and
stdout into <outdir>; the stubs log which tokens their environment held into log.env.
"""
import os
import re
import subprocess
import sys

import yaml

action, work, out = sys.argv[1:4]
kv = dict(a.split("=", 1) for a in sys.argv[4:])
here = os.path.dirname(os.path.abspath(__file__))
doc = yaml.safe_load(open(action))

ctx = {
    "github.event.before": kv.get("before", ""),
    "github.sha": kv.get("sha", ""),
    "github.base_ref": kv.get("base_ref", ""),
    "github.server_url": "https://example.com",
    "github.repository": "o/r",
    "github.run_id": "1",
    "github.event.repository.default_branch": "master",
}
steps = {}
inputs = {}

os.makedirs(out, exist_ok=True)
temp = os.environ["RUNNER_TEMP"]
log = os.path.join(out, "log")
open(log, "w").close()
open(log + ".env", "w").close()
open(os.path.join(out, "stdout"), "w").close()


def term(t):
    t = t.strip()
    if t.startswith("'") and t.endswith("'"):
        return t[1:-1]
    if t.startswith("inputs."):
        return inputs[t[7:]]
    m = re.fullmatch(r"steps\.([\w-]+)\.outputs\.([\w-]+)", t)
    if m:
        return steps.get(m[1], {}).get(m[2], "")
    return ctx[t]


def expr(s):
    def sub(m):
        for t in m[1].split("||"):
            v = term(t)
            if v:
                return v
        return ""

    return re.sub(r"\$\{\{(.*?)\}\}", sub, str(s))


def condition(s):
    s = re.sub(r"\$\{\{(.*)\}\}", r"\1", str(s))

    def val(m):
        return repr(term(m[0]))

    s = re.sub(r"(?:inputs|steps)\.[\w.-]+", val, s)
    return eval(s.replace("&&", " and ").replace("||", " or "))  # noqa: S307


for name, spec in doc["inputs"].items():
    inputs[name] = kv[name] if name in kv else expr(spec.get("default", ""))
inputs["github-token"] = kv.get("token", "")
inputs["cargo-registry-token"] = kv.get("crates-token", "")


def run(index, step):
    outfile = os.path.join(out, f"step{index}.out")
    open(outfile, "w").close()
    # The tokens reach a step only through its env, as on a runner.
    env = {k: v for k, v in os.environ.items() if k not in ("GIT_TOKEN", "GH_TOKEN", "CARGO_REGISTRY_TOKEN")}
    env.update({k: expr(v) for k, v in step.get("env", {}).items()})
    env.update(
        {
            "GITHUB_OUTPUT": outfile,
            "LOG": log,
            "PATH": f"{here}/bin:" + os.environ["PATH"],
            "GITHUB_EVENT_NAME": kv.get("event", "push"),
            "GITHUB_ACTION_PATH": os.path.dirname(os.path.abspath(action)),
            "GITHUB_REF": "refs/heads/" + kv["ref"],
            "GITHUB_REF_NAME": kv["ref"],
            "GITHUB_SHA": kv.get("sha", ""),
            "GITHUB_SERVER_URL": "https://example.com",
            "GITHUB_REPOSITORY": "o/r",
            "GIT_TERMINAL_PROMPT": "0",
        }
    )
    with open(log, "a") as f:
        f.write(f"--- step {step.get('name', index)}\n")
    p = subprocess.run(["bash", "-c", step["run"]], cwd=work, env=env, capture_output=True, text=True)
    with open(os.path.join(out, "stdout"), "a") as f:
        f.write(f"--- {step.get('name', index)} rc={p.returncode}\n{p.stdout}{p.stderr}")
    found = {}
    for line in open(outfile):
        if "=" in line:
            k, v = line.rstrip("\n").split("=", 1)
            found[k] = v
    if "id" in step:
        steps[step["id"]] = found
    return p.returncode


rc = 0
for i, step in enumerate(doc["runs"]["steps"]):
    if "run" not in step or step.get("name") == "Build the release-flow helper":
        continue
    if "if" in step and not condition(step["if"]):
        continue
    rc = run(i, step)
    if rc != 0:
        break

with open(os.path.join(out, "rc"), "w") as f:
    f.write(f"{rc}\n")
with open(os.path.join(out, "outputs"), "w") as f:
    for name, spec in doc.get("outputs", {}).items():
        f.write(f"{name}={expr(spec['value'])}\n")
