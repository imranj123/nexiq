import importlib.util
import json
import os
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("sbom_kernel", os.path.join(HERE, "sbom-kernel.py"))
kernel = importlib.util.module_from_spec(spec)
spec.loader.exec_module(kernel)

MAKEFILE = "# SPDX-License-Identifier: GPL-2.0\nVERSION = 6\nPATCHLEVEL = 12\nSUBLEVEL = 47\nEXTRAVERSION =\nNAME = Baby Opossum Posse\n"


class SbomKernel(unittest.TestCase):
    def test_reads_the_version_from_the_top_makefile(self):
        self.assertEqual(kernel.kernel_version(MAKEFILE), "6.12.47")
        self.assertIsNone(kernel.kernel_version("VERSION = 6\nPATCHLEVEL = 12\n"))

    def test_stamps_the_custom_kernel_with_its_version_and_cpe(self):
        with tempfile.TemporaryDirectory() as d:
            sbom, mk = os.path.join(d, "sbom.json"), os.path.join(d, "Makefile")
            with open(sbom, "w") as f:
                json.dump({"components": [{"bom-ref": "linux", "name": "linux", "version": "custom",
                                           "cpe": "cpe:2.3:o:linux:linux_kernel:custom:-:*:*:*:*:*:*"},
                                          {"bom-ref": "busybox", "version": "1.37.0"}]}, f)
            with open(mk, "w") as f:
                f.write(MAKEFILE)
            self.assertEqual(kernel.main(["sbom-kernel.py", sbom, mk]), 0)
            with open(sbom) as f:
                linux = json.load(f)["components"][0]
            self.assertEqual(linux["version"], "6.12.47")
            self.assertEqual(linux["cpe"], "cpe:2.3:o:linux:linux_kernel:6.12.47:*:*:*:*:*:*:*")

    def test_a_tree_without_a_built_kernel_is_left_alone(self):
        self.assertEqual(kernel.main(["sbom-kernel.py", "/nonexistent/sbom.json", "/nonexistent/Makefile"]), 0)


if __name__ == "__main__":
    unittest.main()
