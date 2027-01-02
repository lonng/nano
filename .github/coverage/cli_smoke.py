"""Check exit codes and streams on the same binary that produces cli.out."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


class CLITest(unittest.TestCase):
    def invoke(self, *args, code=0, **env):
        result = subprocess.run([binary, *args], timeout=20, capture_output=True,
                                text=True, env={**os.environ, **env})
        self.assertEqual(result.returncode, code, result)
        return result.stdout, result.stderr

    def test_version(self):
        out, err = self.invoke("version", "--json")
        self.assertEqual(err, "")
        self.assertTrue(json.loads(out)["version"])

    def test_help(self):
        out, err = self.invoke("--help")
        self.assertEqual(err, "")
        self.assertIn("nano [command]", out)

    def test_unknown_command(self):
        out, err = self.invoke("not-a-command", code=2)
        self.assertEqual(out, "")
        self.assertIn('unknown command "not-a-command"', err)

    def test_missing_go(self):
        with tempfile.TemporaryDirectory() as empty:
            out, err = self.invoke("doctor", "--json", code=1, PATH=empty)
        self.assertEqual(err, "")
        report = json.loads(out)
        self.assertIs(report["ok"], False)
        go = next(c for c in report["checks"] if c["name"] == "go")
        self.assertIs(go["required"], True)
        self.assertEqual(go["status"], "fail")


if __name__ == "__main__":
    binary = Path(sys.argv.pop(1)).resolve(strict=True)
    unittest.main()
