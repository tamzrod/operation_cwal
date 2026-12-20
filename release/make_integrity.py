#!/usr/bin/env python3
"""Generate release/integrity.json for a release bundle (V3-P002-M04).

Covers every bundle asset (bundle.json, templates, installer/renderer
scripts) and every verbatim source asset selected by the manifest. The
installer verifies this manifest and rejects tampered or incomplete
bundles. Regenerate after any intentional bundle change:

  python3 release/make_integrity.py [--bundle-dir D] [--source-root R] [--out F]

Integrity detects corruption and content drift; it does not establish
author authenticity (signing is out of scope).
"""

import argparse
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import install


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bundle-dir", default=str(Path(__file__).resolve().parent))
    parser.add_argument("--source-root", default=None,
                        help="release checkout root for verbatim assets "
                             "(default: parent of --bundle-dir)")
    parser.add_argument("--out", default=None,
                        help="output path (default: <bundle-dir>/integrity.json)")
    args = parser.parse_args()
    bundle_dir = Path(args.bundle_dir).resolve()
    source_root = Path(args.source_root).resolve() if args.source_root else bundle_dir.parent
    out = Path(args.out).resolve() if args.out else bundle_dir / install.INTEGRITY_NAME
    data = install.compute_integrity(bundle_dir, source_root)
    out.write_text(json.dumps(data, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    print(f"WROTE {out}: {len(data['bundle'])} bundle + {len(data['source'])} "
          "verbatim source assets")


if __name__ == "__main__":
    main()
