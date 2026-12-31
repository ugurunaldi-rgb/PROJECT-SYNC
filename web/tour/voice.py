"""Speaks the English lines of script.json with Kokoro (free, Apache 2.0).

usage: python voice.py MODEL_DIR OUT_DIR [SCRIPT]   (pip install kokoro-onnx soundfile)
MODEL_DIR holds kokoro-v1.0.onnx and voices-v1.0.bin from
github.com/thewh1teagle/kokoro-onnx/releases/tag/model-files-v1.0
"""
import json
import sys
from pathlib import Path

import soundfile
from kokoro_onnx import Kokoro

models, out = Path(sys.argv[1]), Path(sys.argv[2])
kokoro = Kokoro(str(models / "kokoro-v1.0.onnx"), str(models / "voices-v1.0.bin"))
lengths = []
for i, line in enumerate(json.loads((Path(sys.argv[3]) if len(sys.argv) > 3 else Path(__file__).parent / "script.json").read_text(encoding="utf-8"))):
    spoken = line["en"].replace("FlingSync", "Fling Sync")
    samples, rate = kokoro.create(spoken, voice="af_heart", speed=0.95, lang="en-us")
    soundfile.write(out / f"{i}.wav", samples, rate)
    lengths.append(len(samples) / rate)
(out / "lengths.json").write_text(json.dumps(lengths))
print(lengths, sum(lengths))
