"""This fork's add-on catalog (.github/workflows/fork-addons.yml).

  addons.py merge --upstream catalog-v2.json --upstream-sig catalog-v2.json.sig --upstream-key KEY \
                  --entry catalog-entry.json [--entry ...] --out catalog.json
      Checks upstream's published catalog-v2.json against its signature with the upstream release key,
      and writes it with each add-on entry given (an add-on release's catalog-entry.json) added: the
      source cmd/mkcatalog signs with the fork's key. An add-on upstream lists already is left as
      upstream lists it. The serial stays upstream's: a device refuses only a lower serial than one it
      has believed, so the fork's catalog is taken where upstream's was, and a device taken back to an
      upstream build still takes upstream's next catalog.

  addons.py check --dir OUT --key KEY
      Checks that both files cmd/mkcatalog wrote verify with KEY (the fork's public key).
"""
import argparse
import base64
import json
import os
import sys

from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey

DOMAINS = {
    "catalog-v2.json": b"TECHO5 add-on catalog v2\n",
    "catalog.json": b"TECHO5 add-on catalog v1\n",
}


def verify(name, body, sig, key):
    pub = Ed25519PublicKey.from_public_bytes(base64.b64decode(key))
    pub.verify(base64.b64decode(sig.strip()), DOMAINS[name] + body)


def merge(a):
    body = open(a.upstream, "rb").read()
    try:
        verify("catalog-v2.json", body, open(a.upstream_sig, "rb").read(), a.upstream_key)
    except Exception as e:
        sys.exit(f"upstream's catalog-v2.json does not verify with the upstream release key: {e!r}")
    cat = json.loads(body)
    if cat.get("format") != 2:
        sys.exit(f"upstream's catalog-v2.json is format {cat.get('format')}, not 2")
    have = {x["id"] for x in cat["addons"]}
    for path in a.entry:
        e = json.load(open(path, encoding="utf-8"))
        if e["id"] in have:
            print(f"{e['id']}: upstream lists it already; upstream's listing is kept")
            continue
        cat["addons"].append(e)
        have.add(e["id"])
        print(f"{e['id']}: added, versions {', '.join(v['version'] for v in e['versions'])}")
    with open(a.out, "w", encoding="utf-8") as f:
        json.dump(cat, f, indent=2, ensure_ascii=False)
        f.write("\n")
    print(f"serial {cat['serial']}, {len(cat['addons'])} add-ons")


def check(a):
    for name in DOMAINS:
        p = os.path.join(a.dir, name)
        try:
            verify(name, open(p, "rb").read(), open(p + ".sig", "rb").read(), a.key)
        except Exception as e:
            sys.exit(f"{name} does not verify with the fork's key: {e!r}")
        print(f"{name}: signed by the fork's key")


def main():
    p = argparse.ArgumentParser()
    sub = p.add_subparsers(dest="cmd", required=True)
    m = sub.add_parser("merge")
    m.add_argument("--upstream", required=True)
    m.add_argument("--upstream-sig", required=True)
    m.add_argument("--upstream-key", required=True)
    m.add_argument("--entry", action="append", default=[])
    m.add_argument("--out", required=True)
    c = sub.add_parser("check")
    c.add_argument("--dir", required=True)
    c.add_argument("--key", required=True)
    a = p.parse_args()
    merge(a) if a.cmd == "merge" else check(a)


if __name__ == "__main__":
    main()
