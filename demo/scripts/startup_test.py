"""Check that launchers preserve optional origin configuration."""
import importlib.util
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import Mock, patch


SCRIPTS = Path(__file__).resolve().parent


class StartupTests(unittest.TestCase):
    def test_development_preserves_origin(self):
        spec = importlib.util.spec_from_file_location("dev_launcher_test", SCRIPTS / "dev.py")
        launcher = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(launcher)
        for origin in [None, "", "http://frontend.test:5174"]:
            with self.subTest(origin=origin), tempfile.TemporaryDirectory() as directory:
                launcher.__file__ = str(Path(directory) / "scripts" / "dev.py")
                env = {} if origin is None else {"PUBLIC_ORIGIN": origin}
                child = Mock(pid=12345, returncode=0)
                child.poll.return_value = 0
                child.wait.return_value = 0
                with patch.dict(os.environ, env, clear=True), \
                        patch.object(launcher.subprocess, "run", return_value=subprocess.CompletedProcess([], 0, stdout="{}")), \
                        patch.object(launcher.subprocess, "Popen", return_value=child) as popen, \
                        patch.object(launcher.signal, "signal"), \
                        patch.object(launcher.os, "killpg"), \
                        patch("builtins.print"):
                    # A child exits immediately after both services are launched.
                    self.assertEqual(launcher.main(), 1)
                self.assertEqual(popen.call_count, 2)
                backend_env = popen.call_args_list[0].kwargs["env"]
                self.assertEqual("PUBLIC_ORIGIN" in backend_env, origin is not None)
                self.assertEqual(backend_env.get("PUBLIC_ORIGIN"), origin)
                self.assertEqual(backend_env["ALLOW_INSECURE_HTTP"], "true")

    def test_production_preserves_origin_and_secure_cookies(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "scripts").mkdir()
            (root / "build").mkdir()
            script = root / "scripts" / "render-start.sh"
            shutil.copyfile(SCRIPTS / "render-start.sh", script)
            binary = root / "build" / "demo"
            binary.write_text(
                "#!/usr/bin/env python3\n"
                "import json, os\n"
                "print(json.dumps({key: os.environ[key] for key in "
                "['PUBLIC_ORIGIN', 'ALLOW_INSECURE_HTTP', 'STATIC_DIR'] if key in os.environ}))\n"
            )
            binary.chmod(0o755)
            for mode in ["all", "api"]:
                for origin in [None, "", "https://frontend.test"]:
                    with self.subTest(mode=mode, origin=origin):
                        env = {
                            "PATH": os.environ["PATH"],
                            "ALLOW_INSECURE_HTTP": "true",
                            "RENDER_EXTERNAL_URL": "https://api.test",
                            "STATIC_DIR": "/existing/static",
                        }
                        if origin is not None:
                            env["PUBLIC_ORIGIN"] = origin
                        result = subprocess.run(["bash", str(script), mode], env=env,
                                                capture_output=True, text=True, check=True)
                        actual = json.loads(result.stdout)
                        self.assertEqual("PUBLIC_ORIGIN" in actual, origin is not None)
                        self.assertEqual(actual.get("PUBLIC_ORIGIN"), origin)
                        self.assertEqual(actual["ALLOW_INSECURE_HTTP"], "false")
                        self.assertEqual(actual["STATIC_DIR"], "" if mode == "api" else "/existing/static")
                with self.subTest(mode=mode, origin="http://frontend.test"):
                    result = subprocess.run(["bash", str(script), mode],
                                            env={"PATH": os.environ["PATH"], "PUBLIC_ORIGIN": "http://frontend.test"},
                                            capture_output=True, text=True)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn("PUBLIC_ORIGIN must use HTTPS", result.stderr)


if __name__ == "__main__":
    unittest.main()
