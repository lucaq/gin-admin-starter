import importlib.util
import io
import shutil
import stat
import subprocess
import tempfile
import unittest
from contextlib import redirect_stdout
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location("upgrade_env", ROOT / "scripts/upgrade-env.py")
upgrade_env = importlib.util.module_from_spec(spec)
spec.loader.exec_module(upgrade_env)

OLD = (b"ADMIN_JWT_SECRET=local-admin-test-credential-1234567890\n"
       b"COMPOSE_MYSQL_USER=devuser\nCOMPOSE_MYSQL_DATABASE=devdb\n"
       b"COMPOSE_MYSQL_PASSWORD=existing-local-db-pass\nCOMPOSE_MYSQL_ROOT_PASSWORD=existing-local-root-pass\n"
       b"COMPOSE_MYSQL_PORT=13306\nCOMPOSE_REDIS_PORT=16379\nCOMPOSE_API_PORT=18080\n"
       b"APP_NAME='Example Admin'\nREDIS_KEY_PREFIX=dev:\n")

class EnvTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="gin-env-test-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        for name in ("scripts", "gin-admin-api", "react-admin-web", "vue-admin-web"):
            (self.root / name).mkdir()
        for name in (".env.example", "gin-admin-api/.env.example", "react-admin-web/.env.example", "vue-admin-web/.env.example", "scripts/init-env.sh"):
            shutil.copy2(ROOT / name, self.root / name)

    def call_upgrade(self, dry=False):
        with redirect_stdout(io.StringIO()):
            upgrade_env.upgrade(self.root, dry)

    def test_fresh_init_is_consistent_and_refuses_overwrite(self):
        subprocess.run(["sh", "scripts/init-env.sh"], cwd=self.root, check=True, capture_output=True)
        files = (".env", "gin-admin-api/.env", "react-admin-web/.env", "vue-admin-web/.env")
        a, b = [upgrade_env.read_values((self.root / path).read_text()) for path in files[:2]]
        values = [a[k] for k in ("ADMIN_JWT_SECRET", "MEMBER_JWT_SECRET", "COMPOSE_MYSQL_PASSWORD", "COMPOSE_MYSQL_ROOT_PASSWORD", "COMPOSE_REDIS_PASSWORD")]
        self.assertEqual(len(set(values)), 5)
        self.assertEqual(b["ADMIN_JWT_SECRET"], a["ADMIN_JWT_SECRET"])
        self.assertEqual(b["MEMBER_JWT_SECRET"], a["MEMBER_JWT_SECRET"])
        self.assertEqual(b["REDIS_PASSWORD"], a["COMPOSE_REDIS_PASSWORD"])
        self.assertIn(a["COMPOSE_MYSQL_PASSWORD"], b["DB_DSN"])
        before = [(self.root / f).read_bytes() for f in files]
        self.assertTrue(all(stat.S_IMODE((self.root / f).stat().st_mode) == 0o600 for f in files))
        second = subprocess.run(["sh", "scripts/init-env.sh"], cwd=self.root, capture_output=True)
        self.assertNotEqual(second.returncode, 0)
        self.assertEqual(before, [(self.root / f).read_bytes() for f in files])

    def test_fresh_init_preserves_prebranded_frontend(self):
        prebranded = self.root / "vue-admin-web/.env"
        custom = b"VITE_APP_NAME='Custom App'\nVITE_API_BASE_URL='/custom-api'\n"
        prebranded.write_bytes(custom)
        subprocess.run(["sh", "scripts/init-env.sh"], cwd=self.root, check=True, capture_output=True)
        self.assertEqual(prebranded.read_bytes(), custom)
        self.assertTrue((self.root / ".env").is_file())
        self.assertTrue((self.root / "gin-admin-api/.env").is_file())
        self.assertTrue((self.root / "react-admin-web/.env").is_file())

    def test_upgrade_preserves_existing_bytes_and_is_idempotent(self):
        p = self.root / ".env"
        p.write_bytes(OLD)
        self.call_upgrade(True)
        self.assertEqual(p.read_bytes(), OLD)
        self.call_upgrade()
        updated = p.read_bytes()
        self.assertTrue(updated.startswith(OLD))
        values = upgrade_env.read_values(updated.decode())
        self.assertEqual(values["COMPOSE_MYSQL_PASSWORD"], "existing-local-db-pass")
        self.assertNotEqual(values["MEMBER_JWT_SECRET"], values["ADMIN_JWT_SECRET"])
        self.assertEqual(len(values["COMPOSE_REDIS_PASSWORD"]), 64)
        self.call_upgrade()
        self.assertEqual(p.read_bytes(), updated)

    def test_native_creation_matches_local_compose_custom_ports(self):
        p = self.root / ".env"
        p.write_bytes(OLD)
        self.call_upgrade()
        values = upgrade_env.read_values(p.read_text())
        with redirect_stdout(io.StringIO()):
            upgrade_env.generate_native(self.root)
        target = self.root / "gin-admin-api/.env"
        native = upgrade_env.read_values(target.read_text())
        self.assertEqual(native["DB_DSN"], "devuser:existing-local-db-pass@tcp(127.0.0.1:13306)/devdb?charset=utf8mb4&parseTime=true&loc=UTC")
        self.assertEqual(native["REDIS_ADDR"], "127.0.0.1:16379")
        self.assertEqual(native["APP_HTTP_ADDR"], "127.0.0.1:18080")
        self.assertEqual(native["MEMBER_JWT_SECRET"], values["MEMBER_JWT_SECRET"])
        self.assertEqual(native["REDIS_PASSWORD"], values["COMPOSE_REDIS_PASSWORD"])
        before = target.read_bytes()
        with redirect_stdout(io.StringIO()):
            upgrade_env.generate_native(self.root)
        self.assertEqual(target.read_bytes(), before)

    def test_external_and_blank_credential_fail_closed(self):
        p = self.root / ".env"
        for tail in (b"COMPOSE_REDIS_ADDR=remote:6379\n", b"COMPOSE_REDIS_PASSWORD=\n"):
            p.write_bytes(OLD + tail)
            with self.assertRaises(ValueError):
                self.call_upgrade()
            self.assertEqual(p.read_bytes(), OLD + tail)

if __name__ == "__main__":
    unittest.main()
