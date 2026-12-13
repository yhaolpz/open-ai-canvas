"""Opt-in Qwen previews for the studio's local ComfyUI connection."""

import re
import time


def _channel():
    try:
        from comfy_execution.utils import get_executing_context
        from server import PromptServer

        context = get_executing_context()
        server = PromptServer.instance
        sid = server.client_id
        if not context or not sid or not sid.startswith("ahab-text-"):
            return None
        prompt_id = context.prompt_id
        if not sid.endswith("-" + prompt_id):
            return None
        socket = server.sockets.get(sid)
        if socket is None:
            return None
        return server, sid, socket, prompt_id
    except (ImportError, AttributeError):
        return None


def studio_completion(complete, llm, *, messages, params, mm):
    channel = _channel()
    if channel is None:
        return complete(llm, messages=messages, params=params)
    chunks = complete(llm, messages=messages, params={**params, "stream": True})
    if isinstance(chunks, dict):
        return chunks
    server, sid, socket, prompt_id = channel

    def send(seq, text):
        if server.sockets.get(sid) is not socket:
            return False
        server.send_sync("ahab_text_delta", {
            "prompt_id": prompt_id, "seq": seq, "delta": text,
        }, sid=sid)
        return True

    try:
        return _collect(chunks, send, mm)
    finally:
        close = getattr(chunks, "close", None)
        if close:
            close()


def _collect(chunks, send, mm):
    # Keep the original result intact for the existing think-stripper, tool
    # validator and history. Only the preview may stop on an ambiguous tag.
    full = []
    pending = ""
    seq = 0
    last = 0.0
    preview = True

    def flush():
        nonlocal pending, preview, seq, last
        if not preview or not pending:
            return
        if not seq:
            pending = pending.lstrip().removeprefix(": ").lstrip()
            # A model can start with an empty or multi-token thinking block.
            if re.match(r"<think\b", pending, flags=re.I):
                end = pending.lower().find("</think>")
                if end < 0:
                    return
                pending = pending[end + len("</think>"):].lstrip()
            if not pending or pending == ":" or "<think>".startswith(pending.lower()):
                return
            if pending.startswith(("{", "```json")):
                preview = False
                return
        # Even a split <tool_call> must never expose its JSON to the chat.
        text, tag, _ = pending.partition("<")
        pending = ""
        if text:
            seq += 1
            try:
                preview = send(seq, text)
            except Exception:
                preview = False
            last = time.monotonic()
        if tag:
            preview = False

    for chunk in chunks:
        if mm.processing_interrupted():
            raise mm.InterruptProcessingException()
        choices = chunk.get("choices")
        if not choices:
            continue
        delta = choices[0].get("delta", {}).get("content")
        if not isinstance(delta, str) or not delta:
            continue
        full.append(delta)
        if preview:
            pending += delta
            if time.monotonic() - last >= 0.08:
                flush()
    flush()
    return {"choices": [{"message": {"content": "".join(full)}}]}
