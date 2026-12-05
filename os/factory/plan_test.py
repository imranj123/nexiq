import base64
import copy
import hashlib
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
import plan as factory

class FactoryPlanTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = tempfile.TemporaryDirectory()
        cls.root = Path(cls.workspace.name)
        cls.private = cls.root/'private.pem'
        cls.public = cls.root/'public.pem'
        def openssl(*args):
            return subprocess.run(['openssl',*map(str,args)],capture_output=True,check=True).stdout
        cls.openssl = staticmethod(openssl)
        openssl('genrsa','-out',cls.private,'2048')
        cls.public.write_bytes(openssl('pkey','-in',cls.private,'-pubout'))
        ec = cls.root/'unit-private.pem'
        openssl('genpkey','-algorithm','EC','-pkeyopt','ec_paramgen_curve:P-256','-out',ec)
        der = openssl('pkey','-in',ec,'-pubout','-outform','DER')
        key = base64.b64encode(der).decode()
        cls.unit = {'serial':'CM5_TEST_01','public_key':key,
          'device_id':base64.b32encode(hashlib.sha256(der).digest()).decode().lower()[:20]}
        cls.artifacts = {}
        for name in ('os','rescue'):
            image = cls.root/(name+'.img'); image.write_bytes(('test fixture '+name).encode())
            sig = openssl('dgst','-sha256','-sign',cls.private,image)
            (cls.root/(name+'.sig')).write_text(factory.sha(image)+'\nts: 1780000000\nrsa2048: '+sig.hex()+'\n')
            cls.artifacts[name] = {'image':image.name,'signature':name+'.sig','sha256':factory.sha(image)}
    @classmethod
    def tearDownClass(cls):
        cls.workspace.cleanup()
    def setUp(self):
        self.manifest = self.root/'manifest.json'
        self.value = {'schema':1,'board':'cm5','compatible':'nexiq-signage-cm5-verified-v1',
          'channel':'dev','os_version':'1.2.3','recovery_version':'2.0.1-rescue.1','artifacts':copy.deepcopy(self.artifacts)}
        self.save()
    def save(self):
        self.manifest.write_text(json.dumps(self.value))
    def test_signed_artifacts_keep_independent_versions_and_cannot_claim_provisioning(self):
        result = factory.plan(self.manifest,self.public,self.unit)
        self.assertTrue(result['dry_run'])
        self.assertFalse(result['provisioned'])
        self.assertFalse(result['shipped'])
        self.assertFalse(result['otp_review_ready'])
        self.assertEqual(result['missing_gates'],list(factory.GATES))
        self.assertEqual(result['recovery_version'],'2.0.1-rescue.1')
        self.assertTrue(result['artifacts']['rescue']['signature_verified'])
        self.assertNotIn('private',json.dumps(result))
    def test_wrong_key_and_tampered_image_are_rejected(self):
        other = self.root/'other.pem'; other_public = self.root/'other-public.pem'
        self.openssl('genrsa','-out',other,'2048')
        other_public.write_bytes(self.openssl('pkey','-in',other,'-pubout'))
        with self.assertRaises(factory.Invalid): factory.plan(self.manifest,other_public,self.unit)
        original = (self.root/'rescue.img').read_bytes()
        original_sig = (self.root/'rescue.sig').read_text()
        try:
            (self.root/'rescue.img').write_bytes(b'tampered')
            # Updating a checksum must still fail cryptographic verification.
            self.value['artifacts']['rescue']['sha256']=factory.sha(self.root/'rescue.img')
            self.save()
            lines = original_sig.splitlines()
            lines[0] = factory.sha(self.root/'rescue.img')
            (self.root/'rescue.sig').write_text('\n'.join(lines)+'\n')
            with self.assertRaises(factory.Invalid): factory.plan(self.manifest,self.public,self.unit)
        finally:
            (self.root/'rescue.img').write_bytes(original)
            (self.root/'rescue.sig').write_text(original_sig)
    def test_legacy_format_wrong_unit_and_escaping_paths_are_rejected(self):
        self.value['compatible']='nexiq-signage-cm5'; self.save()
        with self.assertRaises(factory.Invalid): factory.plan(self.manifest,self.public,self.unit)
        self.value['compatible']='nexiq-signage-cm5-verified-v1'
        self.value['artifacts']['os']['image']='../secret'; self.save()
        with self.assertRaises(factory.Invalid): factory.plan(self.manifest,self.public,self.unit)
        self.value['artifacts']=copy.deepcopy(self.artifacts); self.save()
        bad={**self.unit,'device_id':'a'*20}
        with self.assertRaises(factory.Invalid): factory.plan(self.manifest,self.public,bad)
    def test_evidence_is_bound_to_serial_and_artifact_set(self):
        log = self.root/'bench.log'; log.write_text('external operator fixture; not real bench evidence')
        value={'serial':self.unit['serial'],'manifest_sha256':factory.sha(self.manifest),
          'checks':{gate:{'passed':True,'file':log.name,'sha256':factory.sha(log)} for gate in factory.GATES}}
        evidence=self.root/'evidence.json'; evidence.write_text(json.dumps(value))
        result=factory.plan(self.manifest,self.public,self.unit,evidence)
        self.assertTrue(result['otp_review_ready'])
        self.assertFalse(result['provisioned'])
        value['serial']='OTHER'; evidence.write_text(json.dumps(value))
        with self.assertRaises(factory.Invalid): factory.plan(self.manifest,self.public,self.unit,evidence)
        value['serial']=self.unit['serial']; value['manifest_sha256']='0'*64
        evidence.write_text(json.dumps(value))
        with self.assertRaises(factory.Invalid): factory.plan(self.manifest,self.public,self.unit,evidence)
    def test_existing_records_are_never_overwritten(self):
        unitfile=self.root/'unit.json'; unitfile.write_text(json.dumps(self.unit))
        output=self.root/'existing.json'; output.write_text('keep this')
        result=subprocess.run(['python3',str(Path(factory.__file__)),'--manifest',str(self.manifest),
          '--trusted-key',str(self.public),'--unit',str(unitfile),'--out',str(output)],capture_output=True)
        self.assertNotEqual(result.returncode,0)
        self.assertEqual(output.read_text(),'keep this')

if __name__=='__main__': unittest.main()
