"""Integração: a interface conversando com um tossboxd de verdade (se compilado)."""

import os
import shutil
import subprocess
import tempfile
import time
import unittest

os.environ.setdefault("QT_QPA_PLATFORM", "offscreen")

from PyQt5.QtCore import QCoreApplication  # noqa: E402

from tossbox import api  # noqa: E402

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
DAEMON = os.path.join(ROOT, "dist", "tossboxd")


@unittest.skipUnless(os.access(DAEMON, os.X_OK), "dist/tossboxd não compilado (make build)")
class TestDaemon(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.mkdtemp(prefix="tbx")
        cfg = os.path.join(self.tmp, "cfg")
        os.makedirs(cfg)
        with open(os.path.join(cfg, "tossbox.toml"), "w") as f:
            f.write('[device]\nname = "Teste"\n[receive]\nfolder = "%s"\n[network]\nport = 47%03d\nmulticast_port = 47%03d\n'
                    % (self.tmp, os.getpid() % 1000, os.getpid() % 1000))
        self.run_dir = os.path.join(self.tmp, "run")
        env = dict(os.environ, TOSSBOX_CONFIG_DIR=cfg, TOSSBOX_DATA_DIR=os.path.join(self.tmp, "data"))
        self.proc = subprocess.Popen([DAEMON, "--runtime-dir", self.run_dir], env=env,
                                     stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        self.client = api.ControlClient(self.run_dir)
        for _ in range(50):
            if self.client.alive():
                break
            time.sleep(0.1)

    def tearDown(self):
        self.client.quit()
        try:
            self.proc.wait(5)
        except subprocess.TimeoutExpired:
            self.proc.kill()
        shutil.rmtree(self.tmp, ignore_errors=True)

    def test_calls(self):
        st = self.client.status()
        self.assertEqual(st["name"], "Teste")
        self.assertEqual(len(st["fingerprint"]), 64)
        cfg = self.client.update_config({"device": {"name": "Notebook da Maria"}})
        self.assertEqual(cfg["device"]["name"], "Notebook da Maria")
        with self.assertRaises(api.ApiError) as cm:
            self.client.update_config({"device": {"name": "  "}})
        self.assertEqual(cm.exception.status, 400)
        with self.assertRaises(api.ApiError):
            self.client.send("0" * 64, files=["/etc/hostname"])
        self.assertEqual(self.client.history(), [])

    def test_bad_token(self):
        with open(os.path.join(self.run_dir, "token"), "w") as f:
            f.write("errado\n")
        with self.assertRaises(api.ApiError) as cm:
            self.client.status()
        self.assertEqual(cm.exception.status, 401)

    def test_event_stream(self):
        app = QCoreApplication.instance() or QCoreApplication([])
        got = []
        s = api.EventStream(self.client)
        s.event.connect(lambda t, d: got.append((t, d)))
        s.start()
        deadline = time.time() + 5
        while time.time() < deadline and not any(t == "config" for t, _ in got):
            app.processEvents()
            time.sleep(0.02)
        types = [t for t, _ in got]
        self.assertIn("status", types)
        self.assertIn("config", types)
        self.client.update_config({"device": {"name": "Outro nome"}})
        deadline = time.time() + 5
        while time.time() < deadline and not any(t == "config" and d["device"]["name"] == "Outro nome" for t, d in got):
            app.processEvents()
            time.sleep(0.02)
        s.stop()
        self.assertTrue(any(t == "config" and d["device"]["name"] == "Outro nome" for t, d in got))


if __name__ == "__main__":
    unittest.main()
