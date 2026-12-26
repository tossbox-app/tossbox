package io.github.tossbox_app.tossbox

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.json.JSONObject

// JSON com o mesmo formato que o núcleo Go envia (internal/core/types.go).
class ModelTest {
    private val peer = """{"fingerprint":"AB12","alias":"Notebook","device_type":"desktop","device_model":"Linux","ip":"192.0.2.5","verified":true}"""

    @Test
    fun devicesFromCore() {
        val js = """[{"fingerprint":"AB12","alias":"Notebook","device_model":"Linux","device_type":"desktop","ip":"192.0.2.5","port":53317,
            "protocol":"https","verified":true,"route":"localsend","last_seen":"2026-12-26T09:00:00Z","favorite":true,"auto_accept":false,"paired":true},
            {"fingerprint":"SRV:ff00","alias":"Navegador","device_model":"","device_type":"web","ip":"","port":0,"route":"server","favorite":false,"auto_accept":false,"paired":true,"remote":true}]"""
        val d = Json.devices(js)
        assertEquals(2, d.size)
        assertEquals("Notebook", d[0].alias)
        assertTrue(d[0].favorite && d[0].paired && !d[0].viaServer)
        assertTrue(d[1].viaServer)
        assertEquals(emptyList<Device>(), Json.devices("null"))
    }

    @Test
    fun transferEvents() {
        var s = UiState()
        s = s.reduce("transfer", """{"id":"t1","direction":"in","peer":$peer,"state":"running","bytes":50,"total":200,"files":2,"files_done":0,"current":"a.jpg","text":false,"path":"lan"}""")
        assertEquals(1, s.activeTransfers.size)
        assertEquals(0.25f, s.transfers["t1"]!!.fraction, 0.001f)
        s = s.reduce("transfer", """{"id":"t1","direction":"in","peer":$peer,"state":"done","bytes":200,"total":200,"files":2,"files_done":2,"current":"","text":false,
            "received":[{"id":"1","name":"a.jpg","size":0,"type":"","path":"/data/in/a.jpg"},{"id":"2","name":"b.jpg","size":0,"type":"","path":"/data/in/f/b.jpg"}]}""")
        val t = s.transfers["t1"]!!
        assertTrue(t.finished && t.incoming)
        assertEquals(listOf("/data/in/a.jpg", "/data/in/f/b.jpg"), t.received.map { it.path })
        assertEquals(0, s.activeTransfers.size)
    }

    @Test
    fun requestsAndMessages() {
        var s = UiState()
        s = s.reduce("request", """{"id":"r1","peer":$peer,"files":[{"id":"f","name":"x.pdf","size":1234,"type":"application/pdf"}],"total":1234,"created":"2026-12-26T09:00:00Z"}""")
        assertEquals("x.pdf", s.requests.single().files.single().name)
        s = s.reduce("request_closed", """{"id":"r1","reason":"answered"}""")
        assertTrue(s.requests.isEmpty())
        s = s.reduce("message", """{"id":"m1","peer":$peer,"text":"https://example.com"}""")
        assertEquals("Notebook", s.messages.single().peer.alias)
        s = s.reduce("scanning", "true")
        assertTrue(s.scanning)
        s = s.reduce("unknown_event", "{}")
        assertTrue(s.scanning)
    }

    @Test
    fun settingsRoundTrip() {
        val cfg = """{"device":{"name":"Celular","type":"mobile","model":"Pixel"},"receive":{"folder":"/x","who_can_send":"paired","auto_accept":true,"pin":"1234"},
            "network":{"localsend":true,"port":53317},"server":{"enabled":true,"address":"https://share.example.com"},"interface":{}}"""
        val st = Json.settings(cfg)
        assertEquals(Settings("Celular", "paired", true, "1234", true, 53317, true, "https://share.example.com"), st)
        val patch = JSONObject(Json.settingsPatch(st.copy(name = "Novo", pin = "")))
        assertEquals("Novo", patch.getJSONObject("device").getString("name"))
        assertEquals("", patch.getJSONObject("receive").getString("pin"))
        // A pasta de recebimento nunca vai no patch: o núcleo a mantém dentro do app.
        assertFalse(patch.getJSONObject("receive").has("folder"))
    }

    @Test
    fun serverAndSnapshot() {
        val snap = """{"status":{"version":"0.3.0-alpha","name":"Celular","fingerprint":"FF","port":53317,"addresses":["192.0.2.20"],"localsend":true,"multicast":true,"receiving":true},
            "config":{"device":{"name":"Celular"},"receive":{"who_can_send":"everyone"},"network":{"localsend":true},"server":{}},
            "devices":[],"server":{"enabled":true,"address":"https://share.example.com","state":"connected","member":true,"id":"aa",
            "paired":[{"id":"b1","pub":"KEY","name":"Notebook","kind":"desktop","server":"https://share.example.com","paired":"2026-12-26T09:00:00Z","online":true}]},
            "transfers":null,"requests":null,"history":[{"id":"h","time":"2026-12-26T09:00:00Z","direction":"out","peer":$peer,"files":[{"id":"","name":"a.txt","size":3,"type":""}],"state":"done"}]}"""
        val s = Json.snapshot(snap)
        assertTrue(s.status.receiving)
        assertEquals(listOf("192.0.2.20"), s.status.addresses)
        assertTrue(s.server.connected && s.server.member)
        assertEquals("Notebook", s.server.paired.single().name)
        assertEquals(1, s.history.size)
        val s2 = s.reduce("history_cleared", "null")
        assertTrue(s2.history.isEmpty())
    }

    @Test
    fun pairCode() {
        val p = Json.pairCode("""{"code":"123456","expires":1798280000,"link":"https://share.example.com/#pair=123456&k=K","qr":["101","010","101"]}""")
        assertEquals("123456", p.code)
        assertEquals(3, p.qr.size)
    }
}
