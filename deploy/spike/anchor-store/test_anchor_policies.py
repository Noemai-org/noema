"""SEC-16 / REQ-AUD-007: the click script (docs/security/anchor-aws-click-script.md) must say what aws_check.py proves.

The policies are read from the script itself, so the text a person pastes into the AWS console is the text tested here. A small model of
AWS policy evaluation (explicit deny beats allow; a missing condition key never satisfies a positive operator) answers, for every row of
aws_check.py, whether the policies allow or refuse the request it sends. The model knows only the operators the script uses; any other
operator fails the test rather than being guessed. Nothing here calls AWS. What AWS itself does (the 412 for an overwrite with If-None-Match,
the 403 for a delete inside the lock, the version id on a put) is AWS's, and the first real run of aws_check.py is the only proof of it;
the model marks those rows `store`, not `policy`. All names are SYNTHETIC (AGENT-25).
Run: python3 test_aws_check.py   (this module is loaded there) or python3 -I test_anchor_policies.py from this directory.
"""
import importlib.util
import json
import os
import re
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", "..", ".."))
DOC = os.path.join(REPO, "docs", "security", "anchor-aws-click-script.md")
WORKFLOW = os.path.join(REPO, ".github", "workflows", "anchor-aws.yml")

_spec = importlib.util.spec_from_file_location("aws_check", os.path.join(HERE, "aws_check.py"))
ac = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(ac)

BUCKET = "synthetic-anchor-test"
WRITER, VERIFIER = "anchor-test-writer", "anchor-test-verifier"
PREFIX = "ci-probe/"
KEY = PREFIX + "0" * 32 + ".json"
B_ARN = "arn:aws:s3:::" + BUCKET
O_ARN = B_ARN + "/" + KEY


def read(path):
    with open(path, encoding="utf-8") as f:
        return f.read()


def blocks(text, label):
    """Fenced blocks whose info string is exactly `<lang> <label>`."""
    return re.findall(r"^```[a-z]+ %s\n(.*?)^```$" % re.escape(label), text, re.S | re.M)


def _as_list(v):
    return v if isinstance(v, list) else [v]


def _like(pattern, value):
    rx = "".join(".*" if c == "*" else "." if c == "?" else re.escape(c) for c in pattern)
    return re.fullmatch(rx, value) is not None


def _cond(op, key, want, ctx):
    want, present = _as_list(want), key in ctx
    if op == "Null":
        return (not present) == (str(want[0]).lower() == "true")
    if op == "Bool":
        return present and any(str(ctx[key]).lower() == str(w).lower() for w in want)
    if op == "StringEquals":
        return present and any(ctx[key] == w for w in want)
    if op == "StringNotEquals":
        return (not present) or all(ctx[key] != w for w in want)
    if op == "StringLike":
        return present and any(_like(w, ctx[key]) for w in want)
    raise AssertionError("the model does not know the condition operator %r; extend it or do not use it" % op)


def _applies(st, action, resource, ctx, resource_policy):
    if resource_policy:
        p = st.get("Principal")
        if p not in ("*", {"AWS": "*"}):
            raise AssertionError("bucket policy statement %s has a principal the model cannot judge: %r" % (st.get("Sid"), p))
    elif "Principal" in st:
        raise AssertionError("identity policy statement %s must not carry a Principal" % st.get("Sid"))
    if "Action" in st:
        if not any(_like(a.lower(), action.lower()) for a in _as_list(st["Action"])):
            return False
    elif any(_like(a.lower(), action.lower()) for a in _as_list(st["NotAction"])):
        return False
    if not any(_like(r, resource) for r in _as_list(st["Resource"])):
        return False
    return all(_cond(op, k, v, ctx) for op, kv in st.get("Condition", {}).items() for k, v in kv.items())


def decide(identity, bucket_policy, user, action, resource, ctx=None):
    """'deny-explicit', 'deny-implicit' or 'allow' for one request by one IAM user in the bucket's own account."""
    ctx = dict({"aws:username": user, "aws:SecureTransport": "true"}, **(ctx or {}))
    allowed = False
    for pol, is_resource in ((identity, False), (bucket_policy, True)):
        for st in _as_list(pol["Statement"]):
            if _applies(st, action, resource, ctx, is_resource):
                if st["Effect"] == "Deny":
                    return "deny-explicit"
                allowed = True
    return "allow" if allowed else "deny-implicit"


class PolicyDocument(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.text = read(DOC)

        def one(label):
            found = blocks(cls.text, label)
            assert len(found) == 1, "the script must carry exactly one `json %s` block, found %d" % (label, len(found))
            left = re.findall(r"<[A-Z_]+>", found[0])
            assert set(left) <= {"<BUCKET_NAME>"}, "unknown placeholder in %s: %s" % (label, sorted(set(left)))
            return json.loads(found[0].replace("<BUCKET_NAME>", BUCKET))

        cls.writer, cls.verifier, cls.bucket = one("writer-policy"), one("verifier-policy"), one("bucket-policy")

    def d(self, user, action, resource, ctx=None):
        pol = self.writer if user == WRITER else self.verifier
        return decide(pol, self.bucket, user, action, resource, ctx)

    # --- the rows of aws_check.py -------------------------------------------------------------------------------------------------------
    def test_writer_rows(self):
        put = {"s3:if-none-match": "*", "s3:ObjectCreationOperation": "true"}
        nohdr = {"s3:ObjectCreationOperation": "true"}
        self.assertEqual(self.d(WRITER, "s3:PutObject", O_ARN, put), "allow", "W1: the writer must be able to put a new key")
        self.assertEqual(self.d(WRITER, "s3:PutObject", O_ARN, put), "allow", "W2: policy allows; the store refuses with 412 (row kind: store)")
        self.assertEqual(self.d(WRITER, "s3:PutObject", O_ARN, nohdr), "deny-explicit", "W3: a put without If-None-Match must be refused by the bucket policy")
        self.assertNotEqual(self.d(WRITER, "s3:DeleteObject", O_ARN), "allow", "W4")
        self.assertNotEqual(self.d(WRITER, "s3:DeleteObjectVersion", O_ARN), "allow", "W5")
        self.assertNotEqual(self.d(WRITER, "s3:PutObjectRetention", O_ARN), "allow", "W6")
        self.assertNotEqual(self.d(WRITER, "s3:ListBucket", B_ARN, {"s3:prefix": PREFIX}), "allow", "W7")

    def test_verifier_rows(self):
        for row, action, res, ctx in [
            ("V1-V3", "s3:ListBucketVersions", B_ARN, {"s3:prefix": KEY}),
            ("V4/Z1", "s3:GetObject", O_ARN, None), ("V4/Z1", "s3:GetObjectVersion", O_ARN, None),
            ("V5-V6", "s3:GetObjectRetention", O_ARN, None),
            ("V7", "s3:GetBucketObjectLockConfiguration", B_ARN, None),
            ("V8", "s3:GetBucketVersioning", B_ARN, None),
        ]:
            self.assertEqual(self.d(VERIFIER, action, res, ctx), "allow", "%s needs %s" % (row, action))
        self.assertNotEqual(self.d(VERIFIER, "s3:PutObject", B_ARN + "/" + PREFIX + "verifier-must-not-write.json", {"s3:if-none-match": "*"}), "allow", "V9")
        self.assertNotEqual(self.d(VERIFIER, "s3:DeleteObjectVersion", O_ARN), "allow", "V10")

    # --- the identities are exactly what they are called --------------------------------------------------------------------------------
    WRITES = ["s3:PutObjectRetention", "s3:PutObjectLegalHold", "s3:DeleteObject", "s3:DeleteObjectVersion", "s3:BypassGovernanceRetention",
              "s3:PutBucketObjectLockConfiguration", "s3:PutBucketVersioning", "s3:PutLifecycleConfiguration", "s3:PutBucketPolicy",
              "s3:DeleteBucketPolicy", "s3:DeleteBucket", "s3:PutBucketPublicAccessBlock", "s3:RestoreObject", "s3:ReplicateObject",
              "s3:AbortMultipartUpload", "s3:PutEncryptionConfiguration", "s3:PutObjectTagging", "s3:DeleteObjectTagging"]
    READS = ["s3:GetObject", "s3:GetObjectVersion", "s3:GetObjectRetention", "s3:GetObjectLegalHold", "s3:ListBucket", "s3:ListBucketVersions",
             "s3:GetBucketVersioning", "s3:GetBucketObjectLockConfiguration", "s3:GetBucketPolicy", "s3:GetLifecycleConfiguration", "s3:ListAllMyBuckets"]

    def test_the_writer_is_put_only(self):
        for a in self.WRITES + self.READS:
            for res in (B_ARN, O_ARN):
                self.assertNotEqual(self.d(WRITER, a, res, {"s3:if-none-match": "*"}), "allow", "writer must not be allowed %s on %s" % (a, res))
        outside = B_ARN + "/other-prefix/x.json"
        self.assertNotEqual(self.d(WRITER, "s3:PutObject", outside, {"s3:if-none-match": "*"}), "allow", "writer is scoped to %s" % PREFIX)

    def test_the_verifier_is_read_only(self):
        for a in self.WRITES + ["s3:PutObject"]:
            for res in (B_ARN, O_ARN):
                self.assertNotEqual(self.d(VERIFIER, a, res, {"s3:if-none-match": "*"}), "allow", "verifier must not be allowed %s on %s" % (a, res))
        outside = B_ARN + "/other-prefix/x.json"
        self.assertNotEqual(self.d(VERIFIER, "s3:GetObjectVersion", outside), "allow", "verifier reads only under %s" % PREFIX)
        self.assertNotEqual(self.d(VERIFIER, "s3:ListBucketVersions", B_ARN, {"s3:prefix": "other-prefix/"}), "allow")

    def test_each_identity_policy_is_minimal_on_its_own(self):
        """The denies are a second lock, not the first: with no bucket policy at all, neither identity policy grants more than its job."""
        none = {"Version": "2012-10-17", "Statement": []}
        for a in self.WRITES + self.READS:
            for res in (B_ARN, O_ARN):
                self.assertNotEqual(decide(self.writer, none, WRITER, a, res, {"s3:prefix": PREFIX}), "allow", "writer policy alone grants %s on %s" % (a, res))
        self.assertEqual(decide(self.writer, none, WRITER, "s3:PutObject", O_ARN), "allow", "the writer policy grants the put (the header rule is the bucket policy's)")
        for a in self.WRITES + ["s3:PutObject"]:
            for res in (B_ARN, O_ARN):
                self.assertNotEqual(decide(self.verifier, none, VERIFIER, a, res), "allow", "verifier policy alone grants %s on %s" % (a, res))

    def test_the_bucket_policy_alone_keeps_each_identity_in_its_lane(self):
        """Even if an identity policy were widened to s3:*, the bucket policy's explicit denies hold (defence in depth)."""
        wide = {"Version": "2012-10-17", "Statement": [{"Effect": "Allow", "Action": "s3:*", "Resource": "*"}]}
        for a in self.WRITES + self.READS:
            self.assertEqual(decide(wide, self.bucket, WRITER, a, O_ARN), "deny-explicit", "widened writer must still be refused %s" % a)
        for a in self.WRITES + ["s3:PutObject"]:
            self.assertEqual(decide(wide, self.bucket, VERIFIER, a, O_ARN), "deny-explicit", "widened verifier must still be refused %s" % a)
        self.assertEqual(decide(wide, self.bucket, WRITER, "s3:PutObject", O_ARN, {"s3:if-none-match": "*"}), "allow")
        self.assertEqual(decide(wide, self.bucket, WRITER, "s3:PutObject", O_ARN, {"aws:SecureTransport": "false", "s3:if-none-match": "*"}), "deny-explicit", "plain http")

    def test_the_model_is_not_vacuous(self):
        """A writer policy that also allows delete, or a bucket policy without the if-none-match deny, must be caught by the same checks."""
        loose = json.loads(json.dumps(self.writer))
        loose["Statement"][0]["Action"] = ["s3:PutObject", "s3:DeleteObjectVersion"]
        self.assertEqual(decide(loose, {"Version": "2012-10-17", "Statement": []}, WRITER, "s3:DeleteObjectVersion", O_ARN), "allow")
        no_gate = json.loads(json.dumps(self.bucket))
        no_gate["Statement"] = [s for s in no_gate["Statement"] if "if-none-match" not in json.dumps(s)]
        self.assertEqual(decide(self.writer, no_gate, WRITER, "s3:PutObject", O_ARN, {"s3:ObjectCreationOperation": "true"}), "allow")

    def test_policy_shape(self):
        for name, pol in (("writer", self.writer), ("verifier", self.verifier), ("bucket", self.bucket)):
            self.assertEqual(pol["Version"], "2012-10-17", name)
            sids = [s["Sid"] for s in pol["Statement"]]
            self.assertEqual(len(sids), len(set(sids)), "%s: Sid values must be unique" % name)
            for s in pol["Statement"]:
                self.assertIn(s["Effect"], ("Allow", "Deny"))
                self.assertIn("Principal" in s, (name == "bucket",), "%s: Principal belongs in the bucket policy only" % name)
        self.assertTrue(all(s["Effect"] == "Allow" for s in self.writer["Statement"] + self.verifier["Statement"]), "identity policies only allow; the denies are in the bucket policy")

    # --- the script's text agrees with aws_check.py and the workflow ---------------------------------------------------------------------
    def test_every_row_of_the_check_is_documented(self):
        src = read(os.path.join(HERE, "aws_check.py"))
        rows = re.findall(r'rep\.row\("([A-Z][0-9]+[a-z]?)"', src)
        self.assertGreaterEqual(len(rows), 19, "aws_check.py rows not found")
        for r in rows:
            self.assertRegex(self.text, r"(?m)^\| %s \|" % r, "row %s of aws_check.py has no line in the script's table" % r)

    def test_the_names_the_check_accepts(self):
        section = blocks(self.text, "name-examples")
        self.assertEqual(len(section), 1, "one `text name-examples` block")
        seen = {"bucket accept": 0, "bucket refuse": 0, "region accept": 0, "region refuse": 0}
        for line in section[0].splitlines():
            if not line.strip():
                continue
            kind, _, value = line.partition(": ")
            self.assertIn(kind, seen, line)
            seen[kind] += 1
            rx = ac._BUCKET if kind.startswith("bucket") else ac._REGION
            self.assertEqual(rx.fullmatch(value) is not None, kind.endswith("accept"), line)
        self.assertTrue(all(seen.values()), seen)
        self.assertEqual(ac._REGION.fullmatch("eu-west-1") is not None, True)
        ac.Store(ac.aws_endpoint("eu-west-1"), "eu-west-1", "anchor-test-7k2q9m", "k", "s")

    def test_the_environment_matches_the_workflow(self):
        wf = read(WORKFLOW)
        self.assertIn("environment: anchor-store", wf)
        self.assertIn("`anchor-store`", self.text)
        for kind, label in (("vars", "Variable"), ("secrets", "Secret")):
            names = re.findall(r"\$\{\{ %s\.(ANCHOR_[A-Z_]+) \}\}" % kind, wf)
            self.assertTrue(names, kind)
            for n in names:
                self.assertRegex(self.text, r"(?m)^\| `%s` \| %s \|" % (n, label), "%s %s missing from the script's Environment table" % (label, n))
        src = read(os.path.join(HERE, "aws_check.py"))
        need = re.findall(r'"(ANCHOR_[A-Z_]+)"', re.search(r"need = \[(.*?)\]", src, re.S).group(1))
        self.assertEqual(sorted(need), sorted(re.findall(r"\$\{\{ (?:vars|secrets)\.(ANCHOR_[A-Z_]+) \}\}", wf)), "check and workflow disagree on names")

    def test_the_founders_values_and_the_selftest_paths(self):
        """R27, R45 (2 Jan 2027): the values are the Founder's; a change to the script or to this test triggers the self-test."""
        for must in ("noema-anchor-test-", "`eu-west-3`", "| `RETENTION_DAYS` | `1`."):
            self.assertIn(must, self.text)
        ok = re.compile(r"noema-anchor-test-[a-z0-9]{6}")
        self.assertTrue(ok.fullmatch("noema-anchor-test-7k2q9m") and ac._BUCKET.fullmatch("noema-anchor-test-7k2q9m"))
        ac.Store(ac.aws_endpoint("eu-west-3"), "eu-west-3", "noema-anchor-test-7k2q9m", "k", "s")
        wf = read(WORKFLOW)
        paths = re.search(r"pull_request:\n\s+paths: \[(.*?)\]", wf).group(1)
        for p in ("deploy/spike/anchor-store/test_anchor_policies.py", "docs/security/anchor-aws-click-script.md"):
            self.assertIn("'%s'" % p, paths, "anchor-aws.yml paths: must list " + p)

    def test_the_settings_the_check_depends_on_are_in_the_steps(self):
        for must in ("Object Lock", "Compliance", "Versioning", "ci-probe/", "Block all public access", "Create access key", WRITER, VERIFIER,
                     "Default retention", "Lifecycle", "Bucket policy"):
            self.assertIn(must, self.text, "the script never says: %s" % must)
        self.assertRegex(self.text, r"(?i)governance.{0,80}(not|never|do not)", "the script must warn off Governance mode")

    def test_no_secret_and_no_account_id(self):
        self.assertIsNone(re.search(r"(?<![0-9])[0-9]{12}(?![0-9])", self.text), "a 12-digit number (an account id?) is in the script")
        self.assertIsNone(re.search(r"\b(?:AKIA|ASIA|AIDA|AROA)[0-9A-Z]{12,}\b", self.text), "an access key id pattern is in the script")
        self.assertIsNone(re.search(r"(?<![A-Za-z0-9/+=])[A-Za-z0-9/+=]{40}(?![A-Za-z0-9/+=])", self.text), "a 40-character secret-shaped string is in the script")
        self.assertNotIn("arn:aws:iam::", self.text, "an IAM ARN (it would carry an account id)")


if __name__ == "__main__":
    unittest.main()
