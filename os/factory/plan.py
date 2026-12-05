#!/usr/bin/env python3
"""Verify signed factory artifacts and write a dry-run unit record. No device writes."""
from __future__ import annotations
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

GATES = ('verified_boot_chain', 'cm5_counter_signature', 'encrypted_data_board_binding',
         'secure_element_nonexportable', 'eeprom_signed_rescue', 'interrupted_install',
         'watchdog_reset', 'lockdown_image_audit', 'factory_sacrificial_unit', 'factory_registration')
VERSION = re.compile(r'[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.]+)?\Z')
SHA = re.compile(r'[0-9a-f]{64}\Z')

class Invalid(ValueError):
    pass

def sha(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open('rb') as stream:
        for chunk in iter(lambda: stream.read(1024*1024), b''):
            digest.update(chunk)
    return digest.hexdigest()

def read_json(path: Path) -> dict:
    if path.stat().st_size > 256*1024:
        raise Invalid('JSON exceeds 256 KiB')
    value = json.loads(path.read_text())
    if not isinstance(value, dict):
        raise Invalid('expected a JSON object')
    return value

def artifact_path(root: Path, name: str) -> Path:
    if not isinstance(name, str) or Path(name).is_absolute():
        raise Invalid('artifact paths must be relative')
    path = (root/name).resolve()
    if not path.is_relative_to(root.resolve()) or not path.is_file():
        raise Invalid('artifact must be a file inside the manifest directory')
    return path

def openssl(*args: str) -> bytes:
    result = subprocess.run(['openssl', *args], capture_output=True, timeout=30, check=False)
    if result.returncode:
        raise Invalid('OpenSSL artifact verification failed')
    return result.stdout

def verify_image(root: Path, spec: dict, key: Path) -> dict:
    if not isinstance(spec,dict) or set(spec) != {'image','signature','sha256'}:
        raise Invalid('artifact needs image, signature and sha256')
    image = artifact_path(root, spec['image'])
    sigfile = artifact_path(root, spec['signature'])
    digest = sha(image)
    if spec['sha256'] != digest or image.stat().st_size == 0:
        raise Invalid('artifact checksum mismatch or empty image')
    if sigfile.stat().st_size > 8192:
        raise Invalid('signature file too large')
    lines = sigfile.read_text().splitlines()
    if not lines or lines[0] != digest:
        raise Invalid('Pi signature digest mismatch')
    fields = {}
    for line in lines[1:]:
        name, sep, value = line.partition(': ')
        if not sep or name in fields or name not in ('ts','rsa2048','target-soc'):
            raise Invalid('malformed Pi signature fields')
        fields[name] = value
    if not fields.get('ts','').isdigit() or not re.fullmatch(r'[0-9a-fA-F]{512}', fields.get('rsa2048','')):
        raise Invalid('a signed RSA2048 Pi image is required')
    if fields.get('target-soc','2712') != '2712':
        raise Invalid('signature targets another SoC')
    with tempfile.TemporaryDirectory() as tmp:
        signature = Path(tmp,'rsa.bin')
        signature.write_bytes(bytes.fromhex(fields['rsa2048']))
        openssl('dgst','-sha256','-verify',str(key),'-signature',str(signature),str(image))
    return {'image':spec['image'],'sha256':digest,'signature_sha256':sha(sigfile),'signature_verified':True}

def identity(public_key: str) -> str:
    try:
        der = base64.b64decode(public_key, validate=True)
    except (ValueError,TypeError) as err:
        raise Invalid('invalid public key') from err
    # Canonical P-256 SPKI, also used by devicewire.PublicDER.
    prefix = bytes.fromhex('3059301306072a8648ce3d020106082a8648ce3d03010703420004')
    if len(der) != 91 or not der.startswith(prefix):
        raise Invalid('unit identity must be canonical P-256 SPKI')
    with tempfile.TemporaryDirectory() as tmp:
        key = Path(tmp,'key.der'); key.write_bytes(der)
        openssl('pkey','-pubin','-inform','DER','-in',str(key),'-pubcheck','-noout')
    return base64.b32encode(hashlib.sha256(der).digest()).decode().lower()[:20]

def plan(manifest_path: Path, key: Path, unit: dict, evidence_path: Path|None = None) -> dict:
    manifest = read_json(manifest_path)
    required = {'schema','board','compatible','channel','os_version','recovery_version','artifacts'}
    if set(manifest) != required or manifest['schema'] != 1:
        raise Invalid('unsupported factory manifest')
    if manifest['board'] != 'cm5' or manifest['compatible'] != 'nexiq-signage-cm5-verified-v1':
        raise Invalid('factory security plan requires the future verified CM5 format')
    if manifest['channel'] not in ('dev','beta','stable'):
        raise Invalid('invalid factory channel')
    if not all(isinstance(manifest[name],str) and VERSION.fullmatch(manifest[name]) for name in ('os_version','recovery_version')):
        raise Invalid('OS and independent recovery versions are required')
    if set(unit) != {'serial','device_id','public_key'} or not re.fullmatch(r'[A-Za-z0-9_-]{1,64}',unit['serial']):
        raise Invalid('invalid unit record')
    device_id = identity(unit['public_key'])
    if unit['device_id'] != device_id:
        raise Invalid('unit public key does not match device id')
    openssl('rsa','-pubin','-in',str(key),'-noout')
    if b'(2048 bit)' not in openssl('pkey','-pubin','-in',str(key),'-text','-noout'):
        raise Invalid('customer boot key must be RSA2048')
    key_hash = hashlib.sha256(openssl('pkey','-pubin','-in',str(key),'-outform','DER')).hexdigest()
    if not isinstance(manifest['artifacts'],dict) or set(manifest['artifacts']) != {'os','rescue'}:
        raise Invalid('OS and independently versioned rescue artifacts are required')
    artifacts = {name:verify_image(manifest_path.parent,spec,key) for name,spec in manifest['artifacts'].items()}
    passed = {}
    if evidence_path:
        evidence = read_json(evidence_path)
        if set(evidence) != {'serial','manifest_sha256','checks'} or evidence['serial'] != unit['serial'] or evidence['manifest_sha256'] != sha(manifest_path):
            raise Invalid('evidence belongs to another unit or artifact set')
        if not isinstance(evidence['checks'],dict) or set(evidence['checks']) - set(GATES):
            raise Invalid('unknown evidence check')
        for name,check in evidence['checks'].items():
            if not isinstance(check,dict) or set(check) != {'passed','file','sha256'} or type(check['passed']) is not bool:
                raise Invalid('invalid evidence check')
            file = artifact_path(evidence_path.parent,check['file'])
            if not SHA.fullmatch(check['sha256']) or sha(file) != check['sha256'] or file.stat().st_size == 0:
                raise Invalid('evidence checksum mismatch')
            if check['passed']:
                passed[name] = {'file':check['file'],'sha256':check['sha256']}
    missing = [name for name in GATES if name not in passed]
    return {'schema':1,'dry_run':True,'provisioned':False,'shipped':False,
            'serial':unit['serial'],'device_id':device_id,'public_key':unit['public_key'],
            'board':manifest['board'],'compatible':manifest['compatible'],'channel':manifest['channel'],
            'os_version':manifest['os_version'],'recovery_version':manifest['recovery_version'],
            'manifest_sha256':sha(manifest_path),'customer_public_spki_sha256':key_hash,'artifacts':artifacts,
            'operator_attested_evidence':passed,'missing_gates':missing,'otp_review_ready':not missing,
            'inventory_request':{'serial':unit['serial'],'model':'CM5','public_key':unit['public_key']},
            'stages':['verify artifacts and sacrificial-unit evidence','flash and verify eMMC on official IO Board',
                      'provision and verify non-exportable secure-element identity','allocate DATA and provision per-board encryption secret',
                      'verify signed local/wired rescue and every negative boot path',
                      'register public key in factory inventory and prove allowlist admission',
                      'separate human review of OTP commitment in official Secure Boot Provisioner',
                      'program approved OTP on this unit, read back public fuse state and retest',
                      'record completed unit evidence before shipment']}

def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--manifest',type=Path,required=True)
    parser.add_argument('--trusted-key',type=Path,required=True)
    parser.add_argument('--unit',type=Path,required=True)
    parser.add_argument('--evidence',type=Path)
    parser.add_argument('--out',type=Path,required=True)
    args = parser.parse_args()
    try:
        record = plan(args.manifest,args.trusted_key,read_json(args.unit),args.evidence)
        # A serial's existing record must never be silently overwritten.
        fd = os.open(args.out,os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o640)
        with os.fdopen(fd,'w') as stream:
            json.dump(record,stream,indent=2); stream.write('\n')
    except (Invalid,OSError,ValueError,TypeError,subprocess.TimeoutExpired) as err:
        parser.exit(1,str(err)+'\n')
    print(f"Dry-run record written; {len(record['missing_gates'])} acceptance gates missing. No hardware programmed.")
    return 0

if __name__ == '__main__':
    raise SystemExit(main())
