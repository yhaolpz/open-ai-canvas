"""Offline regression tests for the H3 runner. No models or network required."""
import hashlib
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import check_studio_h3 as gate


class TestCheckpoint(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.dest = Path(folder.name) / 'result.json'
        self.graph = {'raw': {'class_type': 'PreviewAny', 'inputs': {}}}
        self.success = {'job': {'status': {'status_str': 'success', 'completed': True, 'messages': []},
                                'outputs': {'raw': {'text': ['response']}}}}

    @patch.object(gate, 'api')
    def test_busy_queue_submits_nothing(self, api):
        api.return_value = {'queue_running': [['existing']]}
        with self.assertRaisesRegex(RuntimeError, 'busy'):
            gate.execute(self.graph, self.dest)
        api.assert_called_once_with('queue')
        self.assertFalse(self.dest.with_suffix('.pending').exists())

    @patch.object(gate, 'api')
    def test_resume_then_replay_without_resubmitting(self, api):
        api.side_effect = [{}, {'prompt_id': 'job'}, TimeoutError(), self.success]
        with self.assertRaises(TimeoutError):
            gate.execute(self.graph, self.dest)
        with self.assertRaises(RuntimeError):
            gate.execute({}, self.dest)
        saved = gate.execute(self.graph, self.dest)
        self.assertEqual(saved['raw'], 'response')
        self.assertEqual(saved, gate.execute(self.graph, self.dest))
        self.assertEqual([call.args[0] for call in api.call_args_list],
                         ['queue', 'prompt', 'history/job', 'history/job'])
        with self.assertRaises(ValueError):
            gate.execute({}, self.dest)

    @patch.object(gate, 'api')
    def test_lost_post_response_requires_reconciliation(self, api):
        api.side_effect = [{}, TimeoutError()]
        with self.assertRaises(TimeoutError):
            gate.execute(self.graph, self.dest)
        with self.assertRaisesRegex(RuntimeError, 'Unknown submission state'):
            gate.execute(self.graph, self.dest)
        self.assertEqual(api.call_count, 2)

    @patch.object(gate, 'api')
    def test_incomplete_history_does_not_pass(self, api):
        self.success['job']['status']['completed'] = False
        api.side_effect = [{}, {'prompt_id': 'job'}, self.success]
        with self.assertRaises(RuntimeError):
            gate.execute(self.graph, self.dest)
        self.assertFalse(self.dest.exists())

    def test_review_must_quote_the_actual_result(self):
        actual = 'start motion end sound'
        evidence = dict(opening='start', motion='motion', ending='end', sound='sound')
        review = dict(format_errors=[], detail_errors=[], evidence=evidence, note='verified')
        receipt = dict(id='job', candidate_hash=hashlib.sha256(actual.encode()).hexdigest(),
                       raw=json.dumps(review))
        self.assertEqual(gate.decision(receipt, actual)['detail_errors'], [])
        with self.assertRaises(ValueError):
            gate.decision(receipt, 'other result')
        evidence['sound'] = 'unrelated evidence'
        receipt['raw'] = json.dumps(review)
        self.assertTrue(gate.decision(receipt, actual)['detail_errors'])


if __name__ == '__main__':
    unittest.main()
