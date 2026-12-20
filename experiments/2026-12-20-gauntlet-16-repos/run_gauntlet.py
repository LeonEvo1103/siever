#!/usr/bin/env python3
import concurrent.futures, json, os, subprocess, sys, time

SCRATCH = "/Users/leonevomap/.gemini/antigravity/brain/16aaf38e-da3c-4b6e-9668-de2a0f13b511/scratch"
REPOS_DIR = os.path.join(SCRATCH, "challenge-repos")
OUT_DIR = os.path.join(SCRATCH, "gauntlet")
SIEVER = "/Users/leonevomap/.gemini/antigravity/scratch/siever/siever"

REPOS = [
    {"name": "chi", "url": "https://github.com/go-chi/chi.git", "lang": "go",
     "files": "tree.go,mux.go", "test_cmd": "go test -count=1 ."},
    {"name": "cobra", "url": "https://github.com/spf13/cobra.git", "lang": "go",
     "files": "command.go,args.go", "test_cmd": "go test -count=1 ."},
    {"name": "gin", "url": "https://github.com/gin-gonic/gin.git", "lang": "go",
     "files": "tree.go,context.go", "test_cmd": "go test -count=1 ."},
    {"name": "gjson", "url": "https://github.com/tidwall/gjson.git", "lang": "go",
     "files": "gjson.go", "test_cmd": "go test -count=1 ."},
    {"name": "golang-lru", "url": "https://github.com/hashicorp/golang-lru.git", "lang": "go",
     "files": "v2/internal/lru.go,v2/lru.go", "test_cmd": "go test -count=1 ./v2/..."},
    {"name": "lo", "url": "https://github.com/samber/lo.git", "lang": "go",
     "files": "slice.go,map.go", "test_cmd": "go test -count=1 ."},
    {"name": "testify", "url": "https://github.com/stretchr/testify.git", "lang": "go",
     "files": "assert/assertions.go", "test_cmd": "go test -count=1 ./assert"},
    {"name": "zap", "url": "https://github.com/uber-go/zap.git", "lang": "go",
     "files": "logger.go,level.go", "test_cmd": "go test -count=1 ."},
    {"name": "uuid", "url": "https://github.com/google/uuid.git", "lang": "go",
     "files": "uuid.go,version7.go", "test_cmd": "go test -count=1 ."},
    {"name": "httprouter", "url": "https://github.com/julienschmidt/httprouter.git", "lang": "go",
     "files": "tree.go,router.go", "test_cmd": "go test -count=1 ."},
    {"name": "gorilla-mux", "url": "https://github.com/gorilla/mux.git", "lang": "go",
     "files": "mux.go,route.go", "test_cmd": "go test -count=1 ."},
    {"name": "go-toml", "url": "https://github.com/pelletier/go-toml.git", "lang": "go",
     "files": "unmarshal.go,marshaler.go", "test_cmd": "go test -count=1 ."},
    {"name": "rust-semver", "url": "https://github.com/dtolnay/semver.git", "lang": "rust",
     "files": "src/parse.rs,src/eval.rs", "test_cmd": "cargo test", "build_cmd": "cargo test --no-run"},
    {"name": "serde-json", "url": "https://github.com/serde-rs/json.git", "lang": "rust",
     "files": "src/de.rs,src/number.rs", "test_cmd": "cargo test --lib", "build_cmd": "cargo test --lib --no-run"},
    {"name": "node-semver", "url": "https://github.com/npm/node-semver.git", "lang": "js",
     "files": "classes/semver.js,classes/range.js", "test_cmd": "npm test", "setup": "npm install --no-audit --no-fund"},
    {"name": "dayjs", "url": "https://github.com/iamkun/dayjs.git", "lang": "js",
     "files": "src/index.js", "test_cmd": "npx jest test/manipulate.test.js test/parse.test.js test/query.test.js test/format.test.js", "setup": "npm install --no-audit --no-fund"},
]

os.makedirs(REPOS_DIR, exist_ok=True)
os.makedirs(OUT_DIR, exist_ok=True)

def run_cmd(cmd, cwd=None, timeout=300):
    return subprocess.run(cmd, cwd=cwd, shell=isinstance(cmd, str),
                          stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=timeout)

def prepare_repo(r):
    dest = os.path.join(REPOS_DIR, r["name"])
    if not os.path.exists(dest):
        res = run_cmd(["git", "clone", "--depth", "1", r["url"], dest], timeout=120)
        if res.returncode != 0:
            return False, f"clone failed: {res.stderr.strip()[:200]}"
    if r.get("setup"):
        if not os.path.exists(os.path.join(dest, "node_modules")):
            res = run_cmd(r["setup"], cwd=dest, timeout=180)
            if res.returncode != 0:
                return False, f"setup failed: {res.stderr.strip()[:200]}"
    # Verify files exist; if none match, let siever auto-select top source files.
    valid_files = [f for f in r["files"].split(",") if os.path.exists(os.path.join(dest, f))]
    r["resolved_files"] = ",".join(valid_files)
    return True, dest

def challenge_one(r):
    t0 = time.time()
    ok, info = prepare_repo(r)
    if not ok:
        return {"name": r["name"], "lang": r["lang"], "status": "prep_error", "error": info, "elapsed_s": round(time.time() - t0, 1)}
    dest = info
    out_json = os.path.join(OUT_DIR, f"{r['name']}.json")
    test_cmd = r["test_cmd"]
    if r["lang"] == "js":
        nm = os.path.join(dest, "node_modules")
        test_cmd = f"(test -e node_modules || ln -s '{nm}' node_modules) && {test_cmd}"
    cmd = [
        SIEVER, "challenge",
        "--repo", dest,
        "--provider", "codex",
        "--model", "gpt-6.3-astra",
        "--reasoning", "high",
        "--count", "6",
        "--concurrency", "2",
        "--test-cmd", test_cmd,
        "--format", "json",
        "--out", out_json,
    ]
    if r.get("resolved_files"):
        cmd += ["--files", r["resolved_files"]]
    if r.get("build_cmd"):
        cmd += ["--build-cmd", r["build_cmd"]]
    elif r["lang"] == "js":
        cmd += ["--build-cmd", ""]
    try:
        res = run_cmd(cmd, timeout=420)
    except subprocess.TimeoutExpired:
        return {"name": r["name"], "lang": r["lang"], "status": "timeout", "elapsed_s": round(time.time() - t0, 1)}
    elapsed = round(time.time() - t0, 1)
    if res.returncode != 0 or not os.path.exists(out_json):
        return {"name": r["name"], "lang": r["lang"], "status": "run_error",
                "error": (res.stderr or res.stdout).strip()[-400:], "elapsed_s": elapsed}
    with open(out_json) as f:
        data = json.load(f)
    s = data.get("summary", {})
    rec = {
        "name": r["name"], "lang": r["lang"], "status": "ok",
        "files": r["resolved_files"], "elapsed_s": elapsed,
        "score": s.get("score"), "killed": s.get("killed", 0),
        "timeout": s.get("timeout", 0), "survived": s.get("survived", 0),
        "equivalent": s.get("equivalent", 0), "compile_error": s.get("compile_error", 0),
        "apply_error": s.get("apply_error", 0), "valid": s.get("valid", 0),
        "json_path": out_json,
    }
    print(f"[DONE] {r['name']:12s} ({r['lang']:4s}) score={rec['score']} killed={rec['killed']} survived={rec['survived']} equiv={rec['equivalent']} err={rec['compile_error']}/{rec['apply_error']} ({elapsed}s)", flush=True)
    return rec

def main():
    results = []
    with concurrent.futures.ThreadPoolExecutor(max_workers=3) as ex:
        futs = [ex.submit(challenge_one, r) for r in REPOS]
        for f in concurrent.futures.as_completed(futs):
            rec = f.result()
            if rec["status"] != "ok":
                print(f"[FAIL] {rec['name']:12s} ({rec['lang']:4s}) {rec['status']}: {rec.get('error','')}", flush=True)
            results.append(rec)
    results.sort(key=lambda x: x["name"])
    summary_path = os.path.join(OUT_DIR, "summary.json")
    with open(summary_path, "w") as f:
        json.dump(results, f, indent=2, ensure_ascii=False)
    print(f"ALL DONE -> {summary_path}", flush=True)

if __name__ == "__main__":
    main()
