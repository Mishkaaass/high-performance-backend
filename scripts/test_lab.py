"""Offline launcher tests; never access Docker or real credentials."""
import tempfile
import json
from pathlib import Path
import unittest
from unittest.mock import patch
import lab

class LauncherTests(unittest.TestCase):
    def test_owned_state_and_permissions(self):
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp); state=root/'.lab'
            with patch.multiple(lab,ROOT=root,STATE=state,ENVFILE=state/'environment',PROJECT='perflab-test'):
                first=lab.prepare(); second=lab.prepare()
                self.assertEqual(first,second)
                self.assertEqual(len(first['LAB_DB_PASSWORD']),64)
                self.assertNotEqual(first['LAB_DB_PASSWORD'],first['LAB_APP_PASSWORD'])
                self.assertEqual((state/'redis.acl').read_text(),lab.acl_text(first['LAB_REDIS_PASSWORD']))
                if __import__('os').name=='posix':
                    self.assertEqual(state.stat().st_mode&0o777,0o700)
                    self.assertEqual((state/'environment').stat().st_mode&0o777,0o600)
                with patch.object(lab,'PROJECT','perflab-other'):
                    with self.assertRaises(RuntimeError):lab.prepare()
    def test_partial_state_does_not_regenerate(self):
        with tempfile.TemporaryDirectory() as temp:
            state=Path(temp)/'.lab';state.mkdir();(state/'redis.acl').write_text('existing')
            with patch.multiple(lab,STATE=state,ENVFILE=state/'environment',PROJECT='perflab-test'):
                with self.assertRaises(RuntimeError):lab.prepare()
                self.assertFalse((state/'environment').exists())
    def test_remote_docker_refused(self):
        with patch('lab.shutil.which',return_value='/usr/bin/docker'),patch('lab.call',side_effect=AssertionError('must not call docker')):
            with self.assertRaises(RuntimeError):lab.docker_local({'DOCKER_HOST':'tcp://remote.example:2375'})
    def test_network_override_validation(self):
        value=lab.network_override('192.168.112.0/28','192.168.112.16/28')
        self.assertEqual(value['networks']['storage']['ipam']['config'][0]['subnet'],'192.168.112.16/28')
        for edge, storage in [('192.168.112.0/28','192.168.112.0/28'),
                              ('8.8.8.0/24','192.168.112.16/28'),
                              ('192.168.112.0/29','192.168.112.16/28'),
                              ('fd00::/64','192.168.112.16/28')]:
            with self.subTest(edge=edge,storage=storage), self.assertRaises((RuntimeError,ValueError)):
                lab.network_override(edge,storage)
    def test_network_override_rejects_extra_fields(self):
        with tempfile.TemporaryDirectory() as temp:
            state=Path(temp)
            value=lab.network_override('192.168.112.0/28','192.168.112.16/28')
            with patch.object(lab,'STATE',state):
                path=state/'networks.compose.json'
                path.write_text(json.dumps(value))
                self.assertIn(str(path),lab.compose_files())
                value['services']={'backend':{'privileged':True}}
                path.write_text(json.dumps(value))
                with self.assertRaises(RuntimeError):lab.compose_files()
    def test_network_preflight_checks_docker_and_host_routes(self):
        with tempfile.TemporaryDirectory() as temp:
            state=Path(temp)
            calls=['', 'net1', json.dumps([{'Name':'existing','IPAM':{'Config':[{'Subnet':'192.168.112.0/28'}]}}]), '[]']
            with patch.object(lab,'STATE',state),patch('lab.sys.platform','linux'),patch('lab.shutil.which',return_value='/usr/sbin/ip'),patch('lab.call',side_effect=calls):
                with self.assertRaisesRegex(RuntimeError,'overlaps existing'):
                    lab.configure_networks({},'192.168.112.0/28','192.168.112.16/28')
                self.assertFalse((state/'networks.compose.json').exists())
            calls=['', '', json.dumps([{'dst':'192.168.112.16/28'}])]
            with patch.object(lab,'STATE',state),patch('lab.sys.platform','linux'),patch('lab.shutil.which',return_value='/usr/sbin/ip'),patch('lab.call',side_effect=calls):
                with self.assertRaisesRegex(RuntimeError,'overlaps host route'):
                    lab.configure_networks({},'192.168.112.0/28','192.168.112.16/28')
                self.assertFalse((state/'networks.compose.json').exists())
            with patch.object(lab,'STATE',state),patch('lab.sys.platform','linux'),patch('lab.shutil.which',return_value='/usr/sbin/ip'),patch('lab.call',side_effect=['','','[]']):
                lab.configure_networks({},'192.168.112.0/28','192.168.112.16/28')
                self.assertTrue((state/'networks.compose.json').is_file())
    def test_plan_traversal(self):
        self.assertEqual(list(lab.walk_plan({'Node Type':'Gather','Plans':[{'Node Type':'Seq Scan'}]})),['Gather','Seq Scan'])

if __name__=='__main__':unittest.main()
