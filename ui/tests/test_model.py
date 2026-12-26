import datetime
import math
import unittest

from tossbox import i18n
from tossbox import model


class TestFormat(unittest.TestCase):
    def setUp(self):
        i18n.set_language("pt-BR")

    def tearDown(self):
        i18n.set_language("pt-BR")

    def test_size_pt(self):
        self.assertEqual(model.format_size(0), "0 B")
        self.assertEqual(model.format_size(999), "999 B")
        self.assertEqual(model.format_size(12_400_000), "12,4 MB")
        self.assertEqual(model.format_size(5_000_000), "5 MB")
        self.assertEqual(model.format_size(150_000_000), "150 MB")
        self.assertEqual(model.format_size(2_500_000_000), "2,5 GB")

    def test_size_en(self):
        i18n.set_language("en")
        self.assertEqual(model.format_size(12_400_000), "12.4 MB")
        self.assertEqual(model.count_files(3), "3 files")

    def test_files_summary(self):
        self.assertEqual(model.files_summary([{"name": "pasta/foto.jpg", "size": 1_200_000}]), "foto.jpg (1,2 MB)")
        self.assertEqual(model.files_summary([{"name": "a", "size": 1000}, {"name": "b", "size": 1000}]),
                         "2 arquivos (2 KB)")

    def test_elide(self):
        s = model.elide_middle("x" * 100, 20)
        self.assertEqual(len(s), 20)
        self.assertIn("…", s)
        self.assertEqual(model.elide_middle("curto", 20), "curto")

    def test_fingerprint(self):
        self.assertEqual(model.short_fingerprint("abcdef0123456789ffff"), "ABCD EF01 2345 6789")


class TestTranslations(unittest.TestCase):
    def test_every_key_has_both_languages(self):
        for key, pair in i18n.STRINGS.items():
            self.assertEqual(len(pair), 2, key)
            self.assertTrue(pair[0] and pair[1], key)
            # os mesmos campos {x} nos dois idiomas
            import re
            self.assertEqual(sorted(re.findall(r"{(\w+)}", pair[0])), sorted(re.findall(r"{(\w+)}", pair[1])), key)

    def test_default_is_portuguese(self):
        i18n.set_language(None)
        self.assertEqual(i18n.tr("req.accept"), "Aceitar")
        i18n.set_language("en")
        self.assertEqual(i18n.tr("req.accept"), "Accept")
        i18n.set_language("pt-BR")


class TestRadar(unittest.TestCase):
    def test_no_overlap(self):
        for n in range(1, 13):
            for (w, h) in ((760, 500), (560, 380), (1200, 800)):
                pts = model.radar_positions(n, w, h)
                self.assertEqual(len(pts), n)
                for i in range(n):
                    for j in range(i + 1, n):
                        d = math.dist(pts[i], pts[j])
                        if n <= 6 and (w, h) != (560, 380):
                            self.assertGreaterEqual(d, 110, (n, w, h, pts))

    def test_above_this_computer(self):
        pts = model.radar_positions(3, 760, 500, center_y=420)
        for x, y in pts:
            self.assertLess(y, 420 - 60)
            self.assertTrue(0 < x < 760)

    def test_single_device_centered(self):
        (x, y), = model.radar_positions(1, 800, 500, center_y=420)
        self.assertAlmostEqual(x, 400)


class TestTransfers(unittest.TestCase):
    def setUp(self):
        i18n.set_language("pt-BR")

    def t(self, **kw):
        base = {"id": "1", "direction": "out", "peer": {"alias": "Notebook da Maria"}, "state": "running",
                "bytes": 5_000_000, "total": 10_000_000, "files": 2, "files_done": 1, "current": "a/foto.jpg"}
        base.update(kw)
        return base

    def test_titles(self):
        self.assertEqual(model.transfer_title(self.t()), "Enviando para Notebook da Maria")
        self.assertEqual(model.transfer_title(self.t(direction="in")), "Recebendo de Notebook da Maria")
        self.assertEqual(model.transfer_title(self.t(state="waiting")), "Aguardando Notebook da Maria aceitar…")
        self.assertEqual(model.transfer_title(self.t(state="declined")), "Notebook da Maria recusou")
        self.assertEqual(model.transfer_title(self.t(state="done", text=True)), "Mensagem entregue a Notebook da Maria")
        self.assertEqual(model.transfer_title(self.t(state="pin_required", error="pin_invalid")), "PIN errado")
        self.assertEqual(model.transfer_title(self.t(state="canceled", error="canceled_by_receiver")),
                         "Notebook da Maria cancelou")
        self.assertIn("inacessível", model.transfer_title(self.t(state="failed", error="dial tcp: connection refused")))

    def test_detail_and_fraction(self):
        self.assertEqual(model.transfer_detail(self.t()), "5 MB de 10 MB · foto.jpg")
        self.assertAlmostEqual(model.transfer_fraction(self.t()), 0.5)
        self.assertEqual(model.transfer_fraction(self.t(total=0, state="done")), 1.0)


class TestState(unittest.TestCase):
    def test_apply(self):
        s = model.AppState()
        self.assertTrue(s.apply("devices", [{"fingerprint": "A", "alias": "x"}]))
        self.assertEqual(s.device("A")["alias"], "x")
        s.apply("request", {"id": "r1"})
        self.assertIn("r1", s.requests)
        s.apply("request_closed", {"id": "r1", "reason": "answered"})
        self.assertNotIn("r1", s.requests)
        self.assertFalse(s.apply("message", {"text": "oi"}))

    def test_visible_transfers(self):
        s = model.AppState()
        now = datetime.datetime.now().astimezone()
        old = (now - datetime.timedelta(seconds=60)).isoformat()
        s.apply("transfer", {"id": "a", "state": "running", "started": "2", "updated": now.isoformat()})
        s.apply("transfer", {"id": "b", "state": "done", "started": "1", "updated": now.isoformat()})
        s.apply("transfer", {"id": "c", "state": "done", "started": "0", "updated": old})
        s.apply("transfer", {"id": "d", "state": "asking", "started": "3", "updated": now.isoformat()})
        ids = [t["id"] for t in s.visible_transfers(now.timestamp())]
        self.assertEqual(ids, ["a", "b"])

    def test_who_label(self):
        i18n.set_language("pt-BR")
        s = model.AppState()
        s.apply("config", {"receive": {"who_can_send": "paired"}})
        self.assertEqual(s.who_label(), "Só favoritos")


class TestMisc(unittest.TestCase):
    def test_icon_theme(self):
        self.assertEqual(model.resolve_icon_theme("auto", True, for_tray=True), "mono-claro")
        self.assertEqual(model.resolve_icon_theme("auto", False, for_tray=True), "mono-escuro")
        self.assertEqual(model.resolve_icon_theme("auto", False), "azul")
        self.assertEqual(model.resolve_icon_theme("mono", True), "mono-claro")
        self.assertEqual(model.resolve_icon_theme("verde", True), "verde")

    def test_history_when(self):
        i18n.set_language("pt-BR")
        now = datetime.datetime(2026, 12, 25, 15, 0).astimezone()
        self.assertEqual(model.history_when(now.replace(hour=9, minute=5).isoformat(), now), "hoje, 09:05")
        y = (now - datetime.timedelta(days=1)).isoformat()
        self.assertTrue(model.history_when(y, now).startswith("ontem"))
        self.assertEqual(model.history_when("lixo", now), "")

    def test_history_lines(self):
        i18n.set_language("pt-BR")
        h = {"direction": "in", "peer": {"alias": "Ana"}, "files": [{"name": "a.jpg"}, {"name": "b.jpg"}]}
        self.assertEqual(model.history_title(h), "Recebido de Ana")
        self.assertEqual(model.history_files_line(h), "a.jpg e mais 1")
        m = {"direction": "in", "peer": {"alias": "Ana"}, "text": "oi\ntudo bem"}
        self.assertEqual(model.history_title(m), "Mensagem de Ana")
        self.assertEqual(model.history_files_line(m), "oi tudo bem")

    def test_avatar_colors_stable(self):
        self.assertEqual(model.avatar_colors("ABC"), model.avatar_colors("ABC"))

    def test_dark_detection(self):
        self.assertTrue(model.is_dark_color(30, 30, 32))
        self.assertFalse(model.is_dark_color(245, 245, 247))


if __name__ == "__main__":
    unittest.main()
