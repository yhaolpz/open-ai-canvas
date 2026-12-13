import sys
import unittest
from types import SimpleNamespace
from unittest.mock import patch

import studio_text_stream as stream


def tokens(*items):
    yield {"choices": [{"delta": {"role": "assistant", "reasoning_content": "hidden"}}]}
    for text in items:
        yield {"choices": [{"delta": {"content": text}}]}
    yield {"choices": []}


class StudioStreamTests(unittest.TestCase):
    def setUp(self):
        self.mm = SimpleNamespace(processing_interrupted=lambda: False, InterruptProcessingException=InterruptedError)

    def collect(self, pieces, sink):
        with patch.object(stream.time, "monotonic", side_effect=range(1, 500)):
            out = stream._collect(tokens(*pieces), sink, self.mm)
        return out["choices"][0]["message"]["content"]

    def test_private_markup_never_reaches_preview(self):
        events = []
        pieces = ["<thi", "nk>private", "</th", "ink>", "你", "好", "<", 'tool_call>{"name":"x"}</tool_call>']
        self.assertEqual(self.collect(pieces, lambda i, t: events.append((i, t)) or True), "".join(pieces))
        self.assertEqual(events, [(1, "你"), (2, "好")])
        for pieces in [["<", "tool_call>", "secret"], ["{", '"name":"example"}']]:
            self.collect(pieces, lambda i,t: events.append(t))
        self.assertEqual(len(events), 2)

    def test_disconnect_keeps_final_result(self):
        def gone(*_):
            raise OSError()
        self.assertEqual(self.collect(["第一段", "\n", "第二段"], gone), "第一段\n第二段")

    def test_scope_and_target(self):
        calls = []
        server = SimpleNamespace(sockets={}, client_id="ordinary",
                                 send_sync=lambda kind, data, sid: calls.append((kind, data, sid)))
        context = SimpleNamespace(prompt_id="p1")
        modules = {"server": SimpleNamespace(PromptServer=SimpleNamespace(instance=server)),
                   "comfy_execution.utils": SimpleNamespace(get_executing_context=lambda: context)}
        args = dict(messages=[], params={"stream": False}, mm=self.mm)
        def complete(llm, **kwargs):
            return tokens("消息") if kwargs["params"]["stream"] else {"regular": True}
        with patch.dict(sys.modules, modules):
            for sid in ("ordinary", "ahab-text-random-p2", "ahab-text-random-p1"):
                server.client_id = sid
                self.assertTrue(stream.studio_completion(complete, None, **args)["regular"])
                server.sockets[sid] = object()
            stream.studio_completion(complete, None, **args)
        self.assertEqual(calls, [("ahab_text_delta", {"prompt_id":"p1","seq":1,"delta":"消息"}, "ahab-text-random-p1")])

    def test_interrupt_closes_generator(self):
        closed = []
        def generate():
            try:
                yield from tokens("内容")
            finally:
                closed.append(True)
        self.mm.processing_interrupted = lambda: True
        with patch.object(stream, "_channel", return_value=(None, "sid", None, "id")):
            with self.assertRaises(InterruptedError):
                stream.studio_completion(lambda *a, **k: generate(), None, messages=[], params={}, mm=self.mm)
        self.assertEqual(closed, [True])


if __name__ == "__main__":
    unittest.main()
