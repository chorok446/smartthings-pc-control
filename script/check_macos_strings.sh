#!/usr/bin/env bash
# Fails if a Korean string in the macOS app has no English translation, a
# translation is unused, or their format specifiers differ.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
find "$PWD/packaging/macos/Sources" -name '*.swift' -print0 | xargs -0 swiftc -c -wmo -parse-as-library \
  -module-name PCControl -emit-localized-strings -emit-localized-strings-path "$out" -o "$out/app.o"
plutil -convert json -o "$out/en.json" packaging/macos/Resources/en.lproj/Localizable.strings
python3 -I - "$out" <<'PY'
import glob, json, re, sys
out = sys.argv[1]
keys = {e["key"] for f in glob.glob(out + "/*.stringsdata")
        for table in json.load(open(f))["tables"].values() for e in table}
keys = {k for k in keys if re.search("[가-힣]", k)}
en = json.load(open(out + "/en.json"))
spec = lambda s: sorted(re.findall(r"%(?:\d+\$)?(?:@|l*[du]|f)", s))
bad = [f"missing: {k}" for k in sorted(keys - en.keys())]
bad += [f"unused: {k}" for k in sorted(en.keys() - keys)]
bad += [f"format: {k}" for k in sorted(keys & en.keys()) if spec(k) != spec(en[k])]
if not keys or bad:
    sys.exit("\n".join(bad) or "no strings extracted")
print(f"{len(keys)} strings translated")
PY
