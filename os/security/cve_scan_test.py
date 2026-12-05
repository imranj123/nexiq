import contextlib
import datetime
import importlib.util
import io
import json
import os
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("cve_scan", os.path.join(HERE, "cve-scan.py"))
scan = importlib.util.module_from_spec(spec)
spec.loader.exec_module(scan)

TODAY = datetime.date(2026, 10, 23)


def match(vid, severity, name="openssl", version="3.5.0", fixed=()):
    return {"vulnerability": {"id": vid, "severity": severity, "fix": {"versions": list(fixed)}},
            "artifact": {"name": name, "version": version}}


class CveScan(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.dir.cleanup)

    def file(self, name, text):
        path = os.path.join(self.dir.name, name)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        return path

    def run_scan(self, matches, waivers="", *extra, sbom=None):
        grype = self.file("grype.json", json.dumps({"matches": matches}))
        w = self.file("waivers.tsv", waivers)
        path = self.file("sbom.json", json.dumps(sbom)) if sbom else "sbom.json"
        out = io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(io.StringIO()):
            code = scan.main([path, "--grype-json", grype, "--waivers", w, "--today", TODAY.isoformat(), *extra])
        return code, out.getvalue()

    def test_a_cve_buildroot_patched_does_not_fail(self):
        sbom = {"components": [{"bom-ref": "libopenssl", "name": "libopenssl", "version": "3.6.2"}],
                "vulnerabilities": [{"id": "CVE-2026-1001", "analysis": {"state": "resolved_with_pedigree"},
                                     "affects": [{"ref": "libopenssl"}]}]}
        code, out = self.run_scan([match("CVE-2026-1001", "Critical", "libopenssl", "3.6.2")], sbom=sbom)
        self.assertEqual(code, 0)
        self.assertIn("| patched |", out)
        code, _ = self.run_scan([match("CVE-2026-1001", "Critical", "busybox", "1.37.0")], sbom=sbom)
        self.assertEqual(code, 1, "patched in one package, not in another")

    def test_a_critical_finding_fails(self):
        code, out = self.run_scan([match("CVE-2026-1001", "Critical", fixed=["3.5.1"])])
        self.assertEqual(code, 1)
        self.assertIn("| critical | CVE-2026-1001 | openssl 3.5.0 | 3.5.1 | **fails** |", out)

    def test_high_passes_by_default_and_fails_when_asked(self):
        self.assertEqual(self.run_scan([match("CVE-2026-1002", "High")])[0], 0)
        self.assertEqual(self.run_scan([match("CVE-2026-1002", "High")], "", "--fail-on", "high")[0], 1)

    def test_a_waiver_in_force_lets_it_through(self):
        code, out = self.run_scan([match("CVE-2026-1001", "Critical")],
                                  "CVE-2026-1001\t2026-11-30\tthe image never builds the vulnerable module\n")
        self.assertEqual(code, 0)
        self.assertIn("waived", out)

    def test_a_lapsed_waiver_fails_again(self):
        code, _ = self.run_scan([match("CVE-2026-1001", "Critical")],
                                "CVE-2026-1001\t2026-10-22\tthe image never builds the vulnerable module\n")
        self.assertEqual(code, 1)

    def test_malformed_waivers_stop_the_scan(self):
        for bad in ["CVE-2026-1001\t2026-11-30\n",
                    "not-a-cve\t2026-11-30\ta long enough reason\n",
                    "CVE-2026-1001\t30/11/2026\ta long enough reason\n",
                    "CVE-2026-1001\t2027-12-01\ta long enough reason\n",
                    "CVE-2026-1001\t2026-11-30\tshort\n",
                    "CVE-2026-1001\t2026-11-30\ta long enough reason\nCVE-2026-1001\t2026-11-30\ta long enough reason\n"]:
            with self.subTest(bad=bad):
                self.assertEqual(self.run_scan([], bad)[0], 2)

    def test_comments_and_blank_lines_are_skipped(self):
        self.assertEqual(self.run_scan([], "# header\n\n")[0], 0)

    def test_the_summary_counts_and_orders_worst_first(self):
        code, out = self.run_scan([match("CVE-2026-0003", "Low"), match("CVE-2026-0002", "Medium", "busybox", "1.37"),
                                   match("CVE-2026-0001", "Critical")], "", "--fail-on", "critical")
        self.assertEqual(code, 1)
        self.assertTrue(out.startswith("3 findings: 1 critical, 1 medium, 1 low"))
        self.assertLess(out.index("CVE-2026-0001"), out.index("CVE-2026-0002"))
        self.assertNotIn("CVE-2026-0003", out, "low findings are counted, not listed")

    def test_the_same_finding_twice_is_one_row(self):
        _, out = self.run_scan([match("CVE-2026-1001", "Critical"), match("CVE-2026-1001", "Critical")])
        self.assertEqual(out.count("CVE-2026-1001"), 1)

    def test_nothing_found(self):
        code, out = self.run_scan([])
        self.assertEqual(code, 0)
        self.assertTrue(out.startswith("No known vulnerabilities."))

    def test_only_what_ships_is_scanned_and_a_custom_kernel_is_reported(self):
        def comp(ref, kind, version="1.0"):
            return {"bom-ref": ref, "name": ref, "version": version,
                    "properties": [{"name": "BR_TYPE", "value": kind}]}
        sbom = {"components": [comp("libcurl", "target"), comp("host-python3", "host"),
                               comp("linux", "target", "custom"), comp("uboot", "target")],
                "dependencies": [{"ref": "x", "dependsOn": []}]}
        cut, skipped = scan.shipped(sbom)
        self.assertEqual([c["bom-ref"] for c in cut["components"]], ["libcurl", "uboot"])
        self.assertEqual(skipped, ["linux"])
        self.assertIn("**Not scanned:** linux", scan.summary([], [], {}, "critical", skipped))

    def test_the_checked_in_waivers_are_valid(self):
        scan.read_waivers(os.path.join(HERE, "cve-waivers.tsv"), datetime.date.today())


if __name__ == "__main__":
    unittest.main()
