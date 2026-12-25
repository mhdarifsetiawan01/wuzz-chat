"""P0 contract examples only; no application imports, DB access, or migration.

Run: python3 docs/plans/active/follow-p0-fixtures.py -v
Synthetic IDs and structural message evidence; deliberately no message content.
"""

import unittest


def historical_privacy(private, metadata):
    # Strict equality matches the legacy profile action guards. Unknown data
    # structures are quarantined conservatively, not treated as a new default.
    if private:
        return ("friends", "friends")
    if metadata is None:
        metadata = {}
    if not isinstance(metadata, dict):
        return ("friends", "friends")
    privacy = metadata.get("privacy")
    if privacy is None:
        privacy = {}
    if not isinstance(privacy, dict):
        return ("friends", "friends")
    return tuple("friends" if privacy.get(key) == "friends" else "everyone"
                 for key in ("allow_direct_messages", "allow_calls"))


def historical_inbound(tenant, users, members, senders, blocked=False,
                       kind="direct"):
    # P1 must implement this rule with real SQL and durable checkpoints.
    if (kind != "direct" or len(set(members)) != 2
            or any(users.get(uid) != tenant for uid in members)):
        return None
    if blocked:
        return {uid: "revoked" for uid in members}
    return {uid: "allowed" if uid in senders else "unopened"
            for uid in members}


class P0ContractFixtures(unittest.TestCase):
    def test_historical_privacy_matrix(self):
        cases = [
            (True, None, ("friends", "friends")),
            (True, {"privacy": {"allow_calls": "everyone"}}, ("friends", "friends")),
            (False, None, ("everyone", "everyone")),
            (False, {}, ("everyone", "everyone")),
            (False, {"privacy": None}, ("everyone", "everyone")),
            (False, {"privacy": {"allow_direct_messages": "friends"}}, ("friends", "everyone")),
            (False, {"privacy": {"allow_calls": "friends"}}, ("everyone", "friends")),
            (False, {"privacy": {"allow_direct_messages": "friends", "allow_calls": "friends"}}, ("friends", "friends")),
            (False, {"privacy": {"allow_calls": "everyone"}}, ("everyone", "everyone")),
            (False, {"privacy": {"allow_calls": "nobody", "allow_direct_messages": "invalid"}}, ("everyone", "everyone")),
            (False, {"privacy": {"allow_calls": ""}}, ("everyone", "everyone")),
            (False, "malformed", ("friends", "friends")),
            (False, {"privacy": []}, ("friends", "friends")),
        ]
        for private, metadata, expected in cases:
            with self.subTest(private=private, metadata=metadata):
                self.assertEqual(historical_privacy(private, metadata), expected)

    def test_historical_dm_evidence(self):
        users = {"A": "t1", "B": "t1", "C": "t2"}
        cases = [
            ([], False, {"A": "unopened", "B": "unopened"}),
            (["A"], False, {"A": "allowed", "B": "unopened"}),
            (["A", "B"], False, {"A": "allowed", "B": "allowed"}),
            (["server"], False, {"A": "unopened", "B": "unopened"}),
            (["A", "B"], True, {"A": "revoked", "B": "revoked"}),
        ]
        for senders, blocked, expected in cases:
            with self.subTest(senders=senders, blocked=blocked):
                self.assertEqual(historical_inbound("t1", users, ["A", "B"],
                                                    senders, blocked), expected)
        self.assertIsNone(historical_inbound("t1", users, ["A", "C"], ["A"]))
        self.assertIsNone(historical_inbound("t1", users, ["A", "missing"], ["A"]))
        self.assertIsNone(historical_inbound("t1", users, ["A"], ["A"]))
        self.assertIsNone(historical_inbound("t1", users, ["A", "B"], ["A"], kind="group"))

    def test_deletion_markers_do_not_remove_sender_evidence(self):
        rows = [{"from_id": "A", "is_deleted": True},
                {"from_id": "B", "deleted_for_users": ["A"], "before_clear": True}]
        self.assertEqual(historical_inbound("t1", {"A": "t1", "B": "t1"},
                                           ["A", "B"], [r["from_id"] for r in rows]),
                         {"A": "allowed", "B": "allowed"})


if __name__ == "__main__":
    unittest.main()
