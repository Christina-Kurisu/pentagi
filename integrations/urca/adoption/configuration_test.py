import copy
import unittest

from configuration import check, load
from fixtures import Fixture
from private import strict, write


class TestConfiguration(unittest.TestCase):
    def setUp(self):
        self.f = Fixture()

    def tearDown(self):
        self.f.close()

    def test_stage_refuses_private_environment_inside_served_or_tool_roots(self):
        f = self.f; f.stage(); path = f.instance / 'appdata' / 'private-env.json'; write(path, f.app); spec = copy.deepcopy(f.spec); spec['app_env_file'] = str(path); write(f.root / 'bad-spec.json', spec)
        refused = f.command('stage', '--release-id', f.release_id, '--config', f.root / 'bad-spec.json', success=False)
        self.assertIn('private input inside served or tool root', refused)

    def test_load_refuses_scope_ports_telemetry_images_and_credential_exposure(self):
        f = self.f; load(f.root / 'spec.json')
        cases = ['endpoint', 'scope', 'ports', 'telemetry', 'image', 'mounts', 'unknown field']
        for mode in cases:
            with self.subTest(mode=mode):
                spec, providers, app = copy.deepcopy(f.spec), copy.deepcopy(f.providers), copy.deepcopy(f.app)
                if mode == 'endpoint':
                    providers['components'][0]['config']['endpoint'] = 'http://example.com/'
                elif mode == 'scope':
                    providers['components'][0]['config']['expected_pid'] = '4243'
                elif mode == 'ports':
                    spec['ports']['web'] = 18443
                elif mode == 'telemetry':
                    app['OTEL_EXPORTER_OTLP_ENDPOINT'] = 'http://unqualified/'
                elif mode == 'image':
                    spec.update(host_mode='docker', image_id='local/app:latest')
                elif mode == 'mounts':
                    spec['private_mounts'].append(str(f.root / 'native.token'))
                else:
                    spec['autodiscover'] = True
                write(f.root / 'spec.json', spec); write(f.root / 'providers.json', providers); write(f.root / 'app.json', app)
                with self.assertRaises(AssertionError):
                    load(f.root / 'spec.json')
        write(f.root / 'spec.json', f.spec); write(f.root / 'providers.json', f.providers); write(f.root / 'app.json', f.app); load(f.root / 'spec.json')

    def test_stage_and_check_refuse_generated_metadata_and_source_drift(self):
        f = self.f; generation = f.stage(); record = check(f.instance, generation)
        app = strict(f.instance / 'generations' / generation / 'app-env.json'); self.assertEqual(app['SERVER_HOST'], '127.0.0.1'); self.assertEqual(app['SERVER_USE_SSL'], 'true')
        path = f.instance / 'generations' / generation / 'gateway.json'; gateway = strict(path); gateway['routes'][0]['policies']['retry']['attempts'] = 2; write(path, gateway)
        with self.assertRaisesRegex(AssertionError, 'generated configuration changed'):
            check(f.instance, generation)
        row = f.instance / 'generations' / generation / 'generation.json'; record['generated_files']['gateway.json'] = '0' * 64; write(row, record)
        with self.assertRaisesRegex(AssertionError, 'generation record changed'):
            check(f.instance, generation)

    def test_check_refuses_credential_and_host_abi_changes(self):
        f = self.f; generation = f.stage(); (f.root / 'native.token').write_text('b' * 64)
        with self.assertRaisesRegex(AssertionError, 'private selection changed'):
            check(f.instance, generation)
        (f.root / 'native.token').write_text('a' * 64); f.library.write_bytes(b'changed ABI')
        with self.assertRaisesRegex(AssertionError, 'host ABI drift'):
            check(f.instance, generation)


if __name__ == '__main__':
    unittest.main()
