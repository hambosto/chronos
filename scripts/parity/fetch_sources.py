#!/usr/bin/env python3
"""Reproduce the pinned source snapshot used by the parity inventories.
Usage: python scripts/parity/fetch_sources.py [cache_dir]
Default cache dir: $PARITY_CACHE_DIR or /tmp/opencode/parity_20261218
(outside the repository).
"""
import concurrent.futures
import os
import pathlib
import re
import subprocess
import sys
import urllib.request

# name, clone_url, ref, commit_sha (exact pins recorded in docs/parity/SOURCES.md)
REPOS = [
    ("api", "https://github.com/temporalio/api.git", "v1.64.6", "4a4b6b7f797bab07566b5cf314f4565fefbbbea5"),
    ("temporal", "https://github.com/temporalio/temporal.git", "v1.33.0", "27a8c6b8ba594e23f2664f08d59dc4c5255c8c5b"),
    ("cli", "https://github.com/temporalio/cli.git", "v1.11.0", "956fa894aeadb1b4697efa33d41fe0eaa71878c1"),
    ("sdk-go", "https://github.com/temporalio/sdk-go.git", "v1.53.0", "5c881a4c9b5e729968ff4a6229a47860f4409ad0"),
    ("ui", "https://github.com/temporalio/ui.git", "v2.61.0", "c6d1aa5241bad0651215c935ba18fcca237f8733"),
    ("ui-server", "https://github.com/temporalio/ui-server.git", "v2.61.0", "db64b46ebea3fc66dda189f6e2ebbd9bf3ae5120"),
    ("sdk-core", "https://github.com/temporalio/sdk-core.git", "v1.4.0", "7b3b3f47bfa49240a5bb07ed328ab277860ad3f6"),
    ("features", "https://github.com/temporalio/features.git", "main", "5ce4b34960fa413473ff96fbfea150cb2b769b0b"),
    ("helm-charts", "https://github.com/temporalio/helm-charts.git", "v1.22.4", "445620e05c0b57141cb3b4523e276a97ce9c9fc7"),
    ("samples-go", "https://github.com/temporalio/samples-go.git", "v1.3.0", "1dd7ba9cdf240e96a2665d83ddd072e645739e1b"),
    ("omes", "https://github.com/temporalio/omes.git", "main", "fd9c5de609877bee57070055e2b3ca4c8fb38fc1"),
    ("nexus-api", "https://github.com/nexus-rpc/api.git", "main", "494165f890be9418c67dfce9c138694fe5c27855"),
    ("worker-controller", "https://github.com/temporalio/temporal-worker-controller.git", "main", "1f9b4306cd0d7071f6c9686ca744271f0bebd123"),
    ("sdk-ts", "https://github.com/temporalio/sdk-typescript.git", "main", "c706c8ee84d4920f8f650746695236501412a7fa"),
    ("sdk-py", "https://github.com/temporalio/sdk-python.git", "main", "0f207b6ce50f0e2eb2f8b5aecbe887ffeb6d920e"),
    ("sdk-java", "https://github.com/temporalio/sdk-java.git", "main", "5cd7c75ac475cfffc34420aa2cb8df69439651d1"),
    ("sdk-dotnet", "https://github.com/temporalio/sdk-dotnet.git", "main", "df145dae9247c9a862d52d5c8225bcc70813d360"),
    ("sdk-php", "https://github.com/temporalio/sdk-php.git", "main", "b3fa829028ba553282a0a2332f3f0ddd1a363dc7"),
    ("sdk-ruby", "https://github.com/temporalio/sdk-ruby.git", "main", "cd4846cec1feac4644fd4127df569a7829a97ac7"),
    ("sdk-rust", "https://github.com/temporalio/sdk-rust.git", "main", "10b3f0694408305959da3409f11f3f2d9f476054"),
]


def git(cwd, *args, check=True):
    return subprocess.run(["git", "-C", str(cwd), *args], check=check,
                          capture_output=True, text=True)


def clone_pinned(src, name, url, ref, sha):
    d = src / name
    if (d / ".git").is_dir():
        head = git(d, "rev-parse", "HEAD").stdout.strip()
        if head != sha:
            print(f"cached {name} has {head} (expected {sha})", file=sys.stderr)
        else:
            print(f"cached {name} {sha}")
        return
    d.mkdir(parents=True, exist_ok=True)
    git(d, "init", "-q")
    git(d, "remote", "add", "origin", url)
    try:
        git(d, "fetch", "-q", "--depth", "1", "origin", sha)
    except subprocess.CalledProcessError:
        git(d, "fetch", "-q", "--depth", "1", "origin", ref)
        sha = git(d, "rev-parse", "FETCH_HEAD").stdout.strip()
    git(d, "checkout", "-q", "--detach", "FETCH_HEAD")
    print(f"fetched {name} {sha}")


def get(url):
    req = urllib.request.Request(url, headers={'User-Agent': 'chronos-parity-research/1.0'})
    with urllib.request.urlopen(req, timeout=30) as r:
        return r.read().decode('utf-8', 'replace')


def download(url, dest):
    if dest.exists() and dest.stat().st_size > 0:
        return
    dest.write_text(get(url))


def fetch_docs(cache):
    text = (cache / 'llms.txt').read_text()
    top = set(re.findall(r'https://docs\.temporal\.io/[^\s)]+', text))
    index_urls = sorted(u for u in top if u.endswith('llms.txt'))
    pages = set(u.rstrip('`\'",.)') for u in top if not u.endswith('llms.txt'))
    for u in index_urls:
        try:
            t = get(u)
            (cache / 'docs' / 'indexes' / u.split('docs.temporal.io/')[1].replace('/', '__')).write_text(t)
            for x in re.findall(r'\((https://docs\.temporal\.io/[^\s)]+)\)', t):
                if not x.endswith('llms.txt'):
                    pages.add(x.rstrip('`\'",.)'))
        except Exception as e:
            print('index error', u, e)

    def valid_page(u):
        if any(bad in u for bad in ('/api/feedback', '/api/mcp', '/api/retrieve', 'llms-full.txt')):
            return False
        rel = u.split('docs.temporal.io/', 1)[-1]
        if any(ch in rel for ch in '`\'"<>'):
            return False
        return True

    valid = sorted(u for u in pages if valid_page(u))
    (cache / 'docs' / 'urls.txt').write_text('\n'.join(valid) + '\n')

    def fetch(u):
        rel = u.split('docs.temporal.io/')[1]
        if not rel.endswith('.md'):
            rel = rel.rstrip('/') + '.md'
        p = cache / 'docs' / 'pages' / rel
        if p.exists() and p.stat().st_size > 0:
            return (u, 'cached')
        p.parent.mkdir(parents=True, exist_ok=True)
        try:
            p.write_text(get(u))
            return (u, 'ok')
        except Exception as e:
            return (u, 'ERR ' + str(e)[:120])

    with concurrent.futures.ThreadPoolExecutor(max_workers=24) as ex:
        results = list(ex.map(fetch, valid))
    print('pages', len(valid), 'fetched', len(list((cache / 'docs' / 'pages').rglob('*.md'))),
          'errors', [r for r in results if r[1].startswith('ERR')])


def main():
    cache = pathlib.Path(sys.argv[1] if len(sys.argv) > 1
                         else os.environ.get('PARITY_CACHE_DIR', '/tmp/opencode/parity_20261218'))
    src = cache / 'src'
    docs = cache / 'docs' / 'pages'
    for d in (src, docs, cache / 'docs' / 'indexes'):
        d.mkdir(parents=True, exist_ok=True)

    failures = []
    with concurrent.futures.ThreadPoolExecutor(max_workers=len(REPOS)) as ex:
        futures = {ex.submit(clone_pinned, src, *repo): repo[0] for repo in REPOS}
        for fut in concurrent.futures.as_completed(futures):
            try:
                fut.result()
            except Exception as e:
                failures.append((futures[fut], e))
    for name, err in failures:
        print(f'clone failed {name}: {err}', file=sys.stderr)
    if failures:
        sys.exit(1)

    for r in ("temporal", "sdk-go", "cli", "ui", "ui-server"):
        download(f"https://api.github.com/repos/temporalio/{r}/releases?per_page=100",
                 cache / f"gh_releases_{r}.json")

    download("https://docs.temporal.io/llms.txt", cache / 'llms.txt')
    fetch_docs(cache)


if __name__ == '__main__':
    main()
