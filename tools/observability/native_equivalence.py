"""Read-only equivalence for explicitly accepted historical five-mode evidence.

This never runs the five modes, executes Docker, builds or loads an image.
"""
import hashlib
import json
import ast
from pathlib import Path
from native_archive import verify_archive
from native_sources import MODES


def sha(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def verify_retained(manifest, root):
    root=Path(root)
    assert manifest['acceptance']=='OWNER_ACCEPTED_FIVE_MODES_ONLY','Historical modes not explicitly accepted'
    assert manifest['executed_source']=='ffdbc419eeee9699fab0def1c7c5132c8e99e776','Wrong accepted executable source'
    directory=Path(manifest['result']).parent
    required={str(directory/name) for name in ('result.json','artifact.json','executed-bindings.json',*['mode-'+mode+'.json' for mode in MODES])}
    assert required<=set(manifest['evidence_files']),'Complete historical evidence bindings required'
    assert manifest['executable_inputs'] and len(manifest['mode_verifier_functions'])==3,'Complete executable/verifier bindings required'
    inventory=manifest['input_inventory']
    present=set(inventory['root_files']+inventory['module_files'])
    for input_root in inventory['roots']:
        for path in (root/input_root).rglob('*'):
            if path.is_file() and (path.suffix in ('.go','.s','.S','.syso') or path.name in ('go.mod','go.sum','Dockerfile')):
                present.add(str(path.relative_to(root)))
    assert present==set(manifest['executable_inputs']),'Executable input inventory changed (addition/deletion)'
    for name,digest in manifest['evidence_files'].items():
        assert sha(root/name)==digest,('Historical evidence differs',name)
    for name,digest in manifest['executable_inputs'].items():
        assert sha(root/name)==digest,('Executable source/dependency binding differs',name)
    for selector,digest in manifest['mode_verifier_functions'].items():
        name,function=selector.split(':');source=(root/name).read_text();tree=ast.parse(source)
        nodes=[node for node in ast.walk(tree) if isinstance(node,ast.FunctionDef) and node.name==function]
        assert len(nodes)==1 and hashlib.sha256(ast.get_source_segment(source,nodes[0]).encode()).hexdigest()==digest,'Historical mode verifier differs'
    result=json.loads((root/manifest['result']).read_text())
    assert result['executed_source']==manifest['executed_source'] and result['status']=='FAILED','Historical attempt status changed'
    assert set(result['modes'])==set(MODES),'Complete five-mode evidence required'
    expected=manifest['artifact']
    assert result['artifact']['docker_image_identity']==expected['root_digest'] and result['artifact']['loaded_archive_identity_verified'] is True,'Actual historical archive load evidence required'
    from native_preflight import validate_workload_probe
    for mode in MODES:
        value=result['modes'][mode]
        assert json.loads((root/directory/('mode-'+mode+'.json')).read_text())==value,'Individual mode evidence differs'
        assert value['status']=='PASS' and value['image']==expected['root_digest'] and value['exit_code']==0
        assert [v['samples'] for v in value['transitions']]==[3100,0]
        assert value['cleanup']['remove_exit']==0 and value['cleanup']['remaining'] is False
        validate_workload_probe(value['initial_probe'],mode,0)
        for transition in value['transitions']:validate_workload_probe(transition['probe'],mode,transition['samples'])
    archive=Path(manifest['archive']);binary=Path(manifest['binary'])
    assert sha(archive)==expected['archive_sha256'],'Retained archive hash differs'
    assert sha(binary)==expected['embedded_executable_sha256'],'Retained binary hash differs'
    observed=verify_archive(archive,expected['embedded_executable_sha256'])
    for key in ('archive_sha256','root_digest','selected_manifest_digest','config_digest','layer_digests','embedded_executable_sha256'):
        assert observed[key]==expected[key],('Retained artifact identity differs',key)
        assert result['artifact'][key]==expected[key],('Historical artifact receipt differs',key)
    return dict(status='EQUIVALENT_FOR_REVIEWED_REUSE',executed_source=manifest['executed_source'],
                artifact=observed,mode_evidence='HISTORICAL ACTUAL EXECUTION; NOT RERUN',
                executable_inputs_verified=len(manifest['executable_inputs']),
                evidence_files_verified=len(manifest['evidence_files']),
                docker_image_availability='NOT CHECKED HERE; runtime precondition must inspect immutable ID',
                scope='Five-mode behavior only. New pair, original-tag reconciliation and independent cleanup remain separate gates.')
