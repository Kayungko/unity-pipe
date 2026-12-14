"""Produce shareable test inputs without uploading a local Unity project or any real logs."""
import hashlib
import json
from pathlib import Path
import struct
import subprocess
import sys
import tempfile
import zlib


def chunk(tag, data):
    return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data))


def image(n):
    # Different frames expose reordered images. The last frame contains the sampled pixel.
    header = struct.pack(">IIBBBBB", 320, 360, 8, 2, 0, 0, 0)
    rows = (b"\0" + bytes([24, 48, n * 20]) * 320) * 330 + (b"\0" + bytes.fromhex("49e0a8") * 320) * 30
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header) + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b"")


def produce(cli, dest, name, status, code, reason):
    steps, checks = [], []
    operations = ["wait", "query", "click", "type", "wait", "query"]
    operations += ["assert", "click", "wait", "query", "wait", "assert"] if not code else ["assert" if code == 20 else "wait"]
    with tempfile.TemporaryDirectory() as tmp:
        for n, op in enumerate(operations, 1):
            state = status if n == len(operations) else "completed"
            step = dict(index=n, op=op, status=state, logs=[dict(message="excluded-console-fixture")])
            digest = None
            if state not in ("timed_out", "cancelled"):
                frame = image(n)
                digest = hashlib.sha256(frame).hexdigest()
                step.update(image=f"step-{n:03d}.png", source="screen", frame=n, imageSha256=digest)
                (Path(tmp) / step["image"]).write_bytes(frame)
            if state == "failed":
                step.update(result=dict(condition="pixel", x=243, y=356, actual="#49E0A8", expected="#FF0000"))
            steps.append(step)
            checks.append(dict(index=n, op=op, status=state, png=digest))
        report = dict(target="Player", status=status, exitCode=code, message=reason, completed=len(steps)-int(bool(code)),
                      failedStep=len(steps) if code else 0, steps=steps)
        (Path(tmp) / "report.json").write_text(json.dumps(report), encoding="utf8")
        target = dest / "reports" / (name + ".html")
        receipt = json.loads(subprocess.check_output([cli, "report-export", "--report-dir", tmp,
                                                     "--output", target, "--json"]))["data"]
        content = target.read_bytes()
        assert b"excluded-console-fixture" not in content
        assert hashlib.sha256(content).hexdigest() == receipt["sha256"]
        assert receipt["verifiedScreenshots"] == sum(bool(s["png"]) for s in checks)
        return dict(file=target.name, sha256=receipt["sha256"], status=status, exitCode=code,
                    failure=report["failedStep"], steps=checks)


if __name__ == "__main__":
    root = Path(sys.argv[2])
    (root / "reports").mkdir(parents=True)
    cases = [("happy", "completed", 0, ""), ("mismatch", "failed", 20, "Expected #FF0000, got #49E0A8"),
             ("timeout", "timed_out", 21, "Deadline exceeded"), ("cancel", "cancelled", 22, "Wait cancelled")]
    result = [produce(sys.argv[1], root, *case) for case in cases]
    (root / "checks.json").write_text(json.dumps(result, indent=2), encoding="utf8")
