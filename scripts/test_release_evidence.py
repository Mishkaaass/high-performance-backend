"""Offline tests of release-evidence validation; no Docker/network calls."""
import unittest
import release_evidence as evidence


class EvidenceTests(unittest.TestCase):
    def setUp(self):
        self.images = {'perflab-test-' + role + ':local': 'sha256:' + str(i) * 64
                       for i, role in enumerate(evidence.ROLES, 1)}
        self.receipt = {'scanned': True, 'images': dict(self.images)}

    def test_valid_exact_images(self):
        self.assertEqual(set(evidence.validate_images(self.receipt, self.images, 'perflab-test')),
                         set(evidence.ROLES))

    def test_reject_unscanned_missing_changed_or_invalid_images(self):
        for receipt, images in [
            ({**self.receipt, 'scanned': False}, self.images),
            (self.receipt, {}),
            (self.receipt, {k: 'sha256:' + 'a' * 64 for k in self.images}),
            ({'scanned': True, 'images': {k: 'bad' for k in self.images}},
             {k: 'bad' for k in self.images}),
        ]:
            with self.subTest(receipt=receipt, images=images), self.assertRaises(RuntimeError):
                evidence.validate_images(receipt, images, 'perflab-test')

    def test_sbom_requires_components(self):
        base = {'bomFormat': 'CycloneDX', 'specVersion': '1.6'}
        self.assertEqual(evidence.validate_sbom({**base, 'components': [{'name': 'go'}]}), 1)
        for data in ({}, {**base, 'components': []}, {**base, 'components': [{}]}):
            with self.assertRaises(RuntimeError):
                evidence.validate_sbom(data)

    def test_inventory_drops_config_and_retains_findings(self):
        image = next(iter(self.images.values()))
        raw = {'Metadata': {'ImageID': image, 'ImageConfig': {'Env': ['DO_NOT_EXPORT']}},
               'Results': [{'Class': 'os-pkgs', 'Type': 'alpine',
                            'Target': 'private/path',
                            'Vulnerabilities': [{'VulnerabilityID': 'EXAMPLE-ID',
                                                 'PkgName': 'sample', 'Severity': 'HIGH',
                                                 'FixedVersion': '', 'Description': 'extra'}],
                            'Licenses': [{'Name': 'MIT', 'PkgName': 'sample', 'FilePath': 'private/path'}]}]}
        report = evidence.sanitize_inventory(raw, image)
        self.assertEqual(report['targets'][0]['vulnerabilities'][0]['Severity'], 'HIGH')
        self.assertEqual(report['targets'][0]['licenses'][0]['Name'], 'MIT')
        self.assertNotIn('DO_NOT_EXPORT', str(report))
        self.assertNotIn('private/path', str(report))
        self.assertNotIn('Description', str(report))
        with self.assertRaises(RuntimeError):
            evidence.sanitize_inventory(raw, 'sha256:' + 'f' * 64)
        with self.assertRaises(RuntimeError):
            evidence.sanitize_inventory({'Metadata': {'ImageID': image}}, image)


if __name__ == '__main__':
    unittest.main()
