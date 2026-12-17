"""Turns an upstream TECHO5 release into this fork's release (.github/workflows/fork-release.yml).

Takes the upstream manifest.json (checked against the upstream release key), and for every daemon it
names puts this fork's build in its place:
  - binaries.<key>      -> <bin-dir>/echod-<key>
  - the flat url entry  -> the build whose upstream hash it carries
  - rootfs.<key>        -> the upstream tarball with its daemon (the file whose hash is the upstream
                           build's) replaced by this fork's, everything else byte for byte as it was
With --extra KEY=DIR, the files under DIR are added to rootfs.KEY too, at the same paths, as root and
mode 0755, unless upstream's tarball already has a file there, which is then kept. (Unused now that
upstream ships the Amazon engine's helpers itself; kept as a generic hook.)
Assets (boot images, kernels, rescue bundles) are left pointing at the upstream release: the fork
changes none of them. A daemon the manifest names that this fork did not build is an error, since a
device updated to it would go back to upstream's channel.

Writes into --out: the builds and tarballs to publish, manifest.json, and manifest.json.sig signed
with the ed25519 seed (base64) in the environment variable FORK_SIGN_KEY.

Usage: python -I release.py --manifest m.json --sig m.json.sig --bin-dir bin --version v1.6.63_aww2
         --base-url https://github.com/OWNER/REPO/releases/download/TAG --release-url URL
         --notes-file notes.md --out out --expect-key <forkKey> [--extra arm=show-rootfs]
"""
import argparse
import base64
import hashlib
import io
import json
import os
import shutil
import sys
import tarfile
import urllib.request

from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey, Ed25519PublicKey

UPSTREAM_KEY = "KVUuQUbhyKwPBbIneqFEvXYSI+3Hkfu/heCTy5YNVMk="  # echod/internal/update/trust.go


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def entry(base_url, path):
    return {"url": base_url + "/" + os.path.basename(path), "sha256": sha256_file(path), "size": os.path.getsize(path)}


def download(url, dest, want):
    req = urllib.request.Request(url, headers={"User-Agent": "techo5-fork-release"})
    with urllib.request.urlopen(req, timeout=600) as r, open(dest, "wb") as f:
        shutil.copyfileobj(r, f, 1 << 20)
    got = sha256_file(dest)
    if got != want["sha256"] or os.path.getsize(dest) != want["size"]:
        sys.exit("%s is not the file the upstream manifest names (%s)" % (url, got))


def member_path(name):
    """A tarball member's name as "./a/b", however the tarball spells it."""
    while name.startswith("./"):
        name = name[2:]
    return "./" + name.strip("/")


def extra_files(root):
    """The files under root, as (archive path "./a/b", local path), in a stable order."""
    out = []
    for d, dirs, files in os.walk(root):
        dirs.sort()
        for f in sorted(files):
            local = os.path.join(d, f)
            out.append(("./" + os.path.relpath(local, root).replace(os.sep, "/"), local))
    return out


def repack(src, dest, old_sha, new_bin, extra=None):
    """Copies tarball src to dest with the one member whose content hashes to old_sha replaced, and
    the files under extra added where the tarball has none."""
    new = open(new_bin, "rb").read()
    swapped = []
    have = set()
    with tarfile.open(src, "r:gz") as tin, tarfile.open(dest, "w:gz", format=tarfile.PAX_FORMAT, compresslevel=9) as tout:
        for m in tin:
            have.add(member_path(m.name))
            if not m.isreg():
                tout.addfile(m)
                continue
            data = tin.extractfile(m).read()
            if hashlib.sha256(data).hexdigest() == old_sha:
                swapped.append(m.name)
                m.size = len(new)
                data = new
            tout.addfile(m, io.BytesIO(data))
        for name, local in extra_files(extra) if extra else []:
            if name in have:
                print("  %s: upstream already has %s, kept" % (os.path.basename(dest), name))
                continue
            parts = name.split("/")
            for i in range(2, len(parts)):
                d = "/".join(parts[:i])
                if d not in have:
                    ti = tarfile.TarInfo(d)
                    ti.type, ti.mode, ti.uid, ti.gid, ti.mtime = tarfile.DIRTYPE, 0o755, 0, 0, int(os.path.getmtime(local))
                    tout.addfile(ti)
                    have.add(d)
            data = open(local, "rb").read()
            ti = tarfile.TarInfo(name)
            ti.size, ti.mode, ti.uid, ti.gid, ti.mtime = len(data), 0o755, 0, 0, int(os.path.getmtime(local))
            tout.addfile(ti, io.BytesIO(data))
            print("  %s: added %s" % (os.path.basename(dest), name))
    if len(swapped) != 1:
        sys.exit("%s: expected one daemon to replace, found %r" % (src, swapped))
    print("  %s: replaced %s" % (os.path.basename(dest), swapped[0]))


def main():
    ap = argparse.ArgumentParser()
    for a in ("--manifest", "--sig", "--bin-dir", "--version", "--base-url", "--release-url", "--notes-file", "--out"):
        ap.add_argument(a, required=True)
    ap.add_argument("--expect-key", required=True, help="the public key the devices check (forkKey)")
    ap.add_argument("--extra", action="append", default=[], metavar="KEY=DIR",
                    help="add the files under DIR to rootfs.KEY")
    args = ap.parse_args()
    extras = dict(e.split("=", 1) for e in args.extra)

    body = open(args.manifest, "rb").read()
    sig = base64.b64decode(open(args.sig, "rb").read().strip())
    try:
        Ed25519PublicKey.from_public_bytes(base64.b64decode(UPSTREAM_KEY)).verify(sig, body)
    except InvalidSignature:
        sys.exit("the upstream manifest's signature is not the upstream release key's")
    m = json.loads(body)
    upstream = m["version"]
    os.makedirs(args.out, exist_ok=True)
    work = os.path.join(args.out, ".upstream")
    os.makedirs(work, exist_ok=True)

    old = {}  # upstream sha256 -> this fork's entry, for the flat entry
    for key, b in sorted(m.get("binaries", {}).items()):
        mine = os.path.join(args.bin_dir, "echod-" + key)
        if not os.path.isfile(mine):
            sys.exit("the upstream manifest names a build for %s and this fork built none (%s)" % (key, mine))
        out = os.path.join(args.out, "echod-" + key)
        shutil.copyfile(mine, out)
        m["binaries"][key] = entry(args.base_url, out)
        old[b["sha256"]] = m["binaries"][key]
        print("binary %s" % key)
    if m.get("url"):
        if m["sha256"] not in old:
            sys.exit("the manifest's flat url is none of its builds")
        e = old[m["sha256"]]
        m["url"], m["sha256"], m["size"] = e["url"], e["sha256"], e["size"]

    for key, r in sorted(m.get("rootfs", {}).items()):
        bkey = key if key in m["binaries"] else "arm"
        name = os.path.basename(r["url"]).replace(upstream, args.version)
        if name == os.path.basename(r["url"]):
            # techo5-spot names its tarball without the version (techo5-spot-rootfs.tar.gz): the
            # fork's copy gets it, so each fork release's files keep their own names.
            stem, dot, ext = name.partition(".")
            if not dot:
                sys.exit("rootfs %s: %s has no extension" % (key, name))
            name = "%s-%s.%s" % (stem, args.version, ext)
        src = os.path.join(work, os.path.basename(r["url"]))
        print("rootfs %s <- %s" % (key, r["url"]))
        download(r["url"], src, r)
        upstream_build = [s for s, e in old.items() if e is m["binaries"][bkey]][0]
        dest = os.path.join(args.out, name)
        repack(src, dest, upstream_build, os.path.join(args.out, "echod-" + bkey), extras.pop(key, None))
        os.remove(src)
        m["rootfs"][key] = entry(args.base_url, dest)
    os.rmdir(work)
    if extras:
        sys.exit("--extra for rootfs the manifest does not name: %s" % ", ".join(sorted(extras)))

    m["version"] = args.version
    m["title"] = (m.get("title") or "TECHO5 " + upstream).replace(upstream, args.version)
    m["release_url"] = args.release_url
    m["notes"] = open(args.notes_file, encoding="utf-8").read().strip()

    manifest = json.dumps(m, indent=2, sort_keys=True).encode() + b"\n"
    open(os.path.join(args.out, "manifest.json"), "wb").write(manifest)
    seed = base64.b64decode(os.environ["FORK_SIGN_KEY"].strip())
    key = Ed25519PrivateKey.from_private_bytes(seed)
    signature = key.sign(manifest)
    # The devices believe only the key their build carries (forkKey in the patch): a secret holding
    # any other key would publish a release no device takes.
    Ed25519PublicKey.from_public_bytes(base64.b64decode(args.expect_key)).verify(signature, manifest)
    open(os.path.join(args.out, "manifest.json.sig"), "w").write(base64.b64encode(signature).decode() + "\n")
    print("manifest %s signed" % args.version)


if __name__ == "__main__":
    main()
