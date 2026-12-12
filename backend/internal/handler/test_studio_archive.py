"""Run with python3 -m unittest test_studio_archive from this directory."""
import gzip
import hashlib
import json
import sqlite3
import unittest
import studio_archive as archive


def execution(owner, key):
    return 'ag' + hashlib.sha256((owner + '\x00' + key).encode()).hexdigest()[:32]


class MigrationTests(unittest.TestCase):
    def setUp(self):
        self.rows = {table: [] for table in archive.TABLES}
        self.ids = [execution('source', key) for key in ('first', 'second')]
        for i, key in enumerate(('first', 'second')):
            rid = self.ids[i]
            self.rows['tasks'].append(dict(id=rid, operation='cloud_agent', agent_execution_ready=0))
            self.rows['cloud_agent_executions'].append(dict(
                id=rid, conversation_id=self.ids[0], parent_id=self.ids[0] if i else '',
                state_json=json.dumps({'request': {'idempotencyKey': key}})))
        self.rows['cloud_agent_message_records'] = [{'run_id': self.ids[1]}]

    def test_partial_includes_both_sides_of_shared_id(self):
        self.rows['canvas_projects'] = [dict(id='canvas01', project_id='', payload_json=json.dumps(self.ids[1]))]
        subset = archive.choose(self.rows, ['canvas'])
        for table in ('tasks', 'cloud_agent_executions'):
            self.assertEqual([r['id'] for r in subset[table]], self.ids)
        self.assertEqual(len(subset['cloud_agent_message_records']), 1)

    def test_read_conversations_after_owner_change(self):
        old = self.ids[1]
        self.rows['cloud_agent_history_archives'] = [dict(run_id=old, payload_gz_ip=gzip.compress(json.dumps([old]).encode()))]
        self.rows['cloud_agent_pi_sessions'] = [dict(run_id=old, session_jsonl=json.dumps({'run':old}))]
        archive.rekey_agent_runs(self.rows, 'source', 'target')
        first, second = [execution('target', key) for key in ('first', 'second')]
        child = self.rows['cloud_agent_executions'][1]
        self.assertEqual((child['id'], child['conversation_id'], child['parent_id']), (second, first, first))
        self.assertTrue(all(t['agent_execution_ready'] for t in self.rows['tasks']))
        self.assertEqual(self.rows['tasks'][1]['id'], second)
        self.assertEqual(self.rows['cloud_agent_message_records'][0]['run_id'], second)
        self.assertEqual(json.loads(self.rows['cloud_agent_pi_sessions'][0]['session_jsonl'])['run'], second)
        self.assertEqual(json.loads(gzip.decompress(self.rows['cloud_agent_history_archives'][0]['payload_gz_ip'])), [second])
        archive.rekey_agent_runs(self.rows, 'target', 'source')
        self.assertEqual(self.rows['tasks'][1]['id'], old)

    def test_missing_execution_task_rejected(self):
        self.rows['tasks'].pop()
        with self.assertRaises(archive.Invalid):
            archive.rekey_agent_runs(self.rows, 'source', 'target')

    def test_nested_personal_settings_removed(self):
        value = {'profile': [{'API_KEY': 'secret', 'headers': {'Authorization':'secret'}, 'prompt':'hello'}], 'personalChannels': ['secret']}
        self.assertEqual(archive.scrub(value), {'profile':[{'prompt':'hello'}]})

    def test_conflicting_records_are_never_overwritten(self):
        conn=sqlite3.connect(':memory:')
        self.addCleanup(conn.close)
        conn.row_factory=sqlite3.Row
        conn.execute('create table assets (id text primary key, title text)')
        conn.execute("insert into assets values ('a','existing')")
        rows = {table: [] for table in archive.TABLES}
        rows['assets']=[dict(id='a',title='existing')]
        self.assertEqual(archive.compare_and_apply(conn, rows),(0,1))
        rows['assets']=[dict(id='b',title='new'),dict(id='a',title='changed')]
        with self.assertRaises(archive.Invalid):archive.compare_and_apply(conn, rows)
        self.assertEqual([tuple(r) for r in conn.execute('select * from assets')],[('a','existing')])


if __name__ == '__main__':
    unittest.main()
