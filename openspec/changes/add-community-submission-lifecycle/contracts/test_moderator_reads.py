"""Synthetic wire/privacy regressions; use the existing pinned contract venv."""
from copy import deepcopy
from pathlib import Path
import unittest
import yaml
from jsonschema import Draft202012Validator
from openapi_spec_validator import validate

DOCUMENT = yaml.safe_load(Path(__file__).with_name('moderator-reads.openapi.yaml').read_text())
IDENTITY = '11111111-1111-4111-8111-111111111111'
REVIEW = dict(review_id=IDENTITY, content_id=IDENTITY, revision_id=IDENTITY,
              quiz_id=IDENTITY, kind='quiz', state='pending',
              pending_at='2026-12-13T00:00:00.123456Z', claim_status='unclaimed',
              can_claim=True, can_decide=False)
QUIZ = dict(question='Synthetic question', options=['A', 'B', 'C', 'D'],
            correct_option=2, explanation='Synthetic explanation')

class ModeratorReadContract(unittest.TestCase):
    def valid(self, name, value):
        root = {'$ref': '#/components/schemas/' + name,
                'components': DOCUMENT['components']}
        return Draft202012Validator(root, format_checker=Draft202012Validator.FORMAT_CHECKER).is_valid(value)

    def test_openapi_and_exact_read_routes(self):
        validate(DOCUMENT)
        self.assertEqual(set(DOCUMENT['paths']), {'/api/v1/content-reviews', '/api/v1/content-reviews/{review_id}'})
        self.assertTrue(all(set(p) == {'get'} for p in DOCUMENT['paths'].values()))

    def test_queue_has_no_private_payload_or_staff_identity(self):
        page = dict(items=[REVIEW], next_cursor=None)
        self.assertTrue(self.valid('Queue', page))
        for field, value in [('correct_option', 2), ('question', 'private'), ('explanation', 'private'), ('claimed_by', IDENTITY)]:
            bad = deepcopy(page); bad['items'][0][field] = value
            self.assertFalse(self.valid('Queue', bad), field)
        bad = deepcopy(page); bad['items'][0]['state'] = 'decided'
        self.assertFalse(self.valid('Queue', bad))

    def test_exact_detail_and_terminal_reconciliation(self):
        detail = dict(review=REVIEW, quiz=QUIZ, decision_id=None)
        self.assertTrue(self.valid('Detail', detail))
        for value in [0, 5, '2']:
            bad = deepcopy(detail); bad['quiz']['correct_option'] = value
            self.assertFalse(self.valid('Detail', bad))
        terminal = deepcopy(detail)
        terminal['review'].update(state='decided', claim_status='mine', can_claim=False)
        terminal.update(quiz=None, decision_id=IDENTITY)
        self.assertTrue(self.valid('Detail', terminal))
        terminal['quiz'] = QUIZ
        self.assertFalse(self.valid('Detail', terminal))

    def test_action_and_error_privacy(self):
        claimed = dict(REVIEW, state='claimed', claim_status='mine', can_claim=False, can_decide=True)
        self.assertTrue(self.valid('Review', claimed))
        claimed['claim_status'] = 'other'
        self.assertFalse(self.valid('Review', claimed))
        denied = dict(status='error', code=40300, msg='forbidden')
        self.assertTrue(self.valid('Error', denied))
        denied['data'] = QUIZ
        self.assertFalse(self.valid('Error', denied))

if __name__ == '__main__':
    unittest.main()
