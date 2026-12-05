#!/usr/bin/env bash
# The OS image's SBOM and its vulnerability scan (os/security/cve-scan.py).
cd "$(dirname "$0")/../.." || exit 1
source os/tests/assert.sh

if PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s os/security -p '*_test.py' >/dev/null 2>&1; then
  pass 'the scan fails on unwaived criticals, honours waivers until they lapse and rejects malformed ones'
else fail 'cve-scan regression suite (python3 -m unittest discover -s os/security -p "*_test.py")'; fi

B=os/docker/build.sh
assert_grep "$B" 'WANT_SBOM=1' 'build.sh has an sbom target'
assert_grep "$B" 'show-info >output/show-info\.json' 'the SBOM comes from the configured tree (make show-info)'
assert_grep "$B" 'utils/generate-cyclonedx -i output/show-info\.json -o output/sbom\.cdx\.json' "Buildroot's own CycloneDX generator writes it"
assert_grep "$B" '-e "WANT_SBOM=\$\{WANT_SBOM\}"' 'the container is told to make it'
assert_grep "$B" 'sbom-kernel\.py output/sbom\.cdx\.json output/build/linux-custom/Makefile' 'the custom kernel gets its real version'

W=.github/workflows/os-image.yml
assert_grep "$W" 'build\.sh "\$BOARD" sbom' 'every OS image build makes its SBOM'
assert_grep "$W" 'cdx\.json' 'the SBOM is attached with the image'
assert_grep "$W" 'cve-scan\.py "out/\$\{sbom\}"' 'and scanned'
assert_grep "$W" 'SIGNING" == pkcs11 \]\]; then' 'a release fails on an unwaived critical'

S=.github/workflows/security.yml
assert_grep "$S" 'startswith\("device-v"\)' 'the weekly run finds the latest OS release'
assert_grep "$S" 'cve-scan\.py "\$sbom"' 'and scans what it shipped'

assert_grep os/security/cve-scan.py '^GRYPE_IMAGE = "anchore/grype:v[0-9]+\.[0-9]+\.[0-9]+"$' 'Grype is pinned to a version'
assert_file os/security/cve-waivers.tsv
finish
