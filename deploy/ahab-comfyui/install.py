"""Install alongside the reviewed ahab_h3_gguf node before starting ComfyUI."""
import hashlib
import os
from pathlib import Path
import shutil
import sys

EXPECTED = "0c6947361c18c4e9d989a22c935858bb35bfe3b18c4be0f0d2b850757773b102"
CALL = "            out = _chat_completion(model.llm, messages=messages, params=params)"
STREAM = """            from .studio_text_stream import studio_completion
            out = studio_completion(_chat_completion, model.llm, messages=messages, params=params, mm=mm)"""


def install(folder):
    node = folder / "nodes.py"
    source = node.read_text()
    original = source.replace(STREAM, CALL)
    if hashlib.sha256(original.encode()).hexdigest() != EXPECTED or original.count(CALL) != 1:
        raise ValueError("Unexpected ahab_h3_gguf node version, no changes made")
    for dest, code in [(folder / "studio_text_stream.py", Path(__file__).with_name("studio_text_stream.py").read_text()),
                       (node, original.replace(CALL, STREAM))]:
        compile(code, str(dest), "exec")
        if dest.exists() and dest.read_text() == code:
            continue
        temp = dest.with_suffix(".py.next")
        temp.write_text(code)
        shutil.copymode(node, temp)
        os.replace(temp, dest)


if __name__ == "__main__":
    install(Path(sys.argv[1]))
