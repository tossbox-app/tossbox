package io.github.tossbox_app.tossbox

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Locale

class UtilTest {
    @Test
    fun sizes() {
        val pt = Locale.forLanguageTag("pt-BR")
        assertEquals("999 B", Util.size(999, pt))
        assertEquals("12 KB", Util.size(12_000, pt))
        assertEquals("3,4 MB", Util.size(3_400_000, pt))
        assertEquals("3.4 MB", Util.size(3_400_000, Locale.US))
        assertEquals("1,2 GB", Util.size(1_200_000_000, pt))
    }

    @Test
    fun errorCodes() {
        assertEquals("bad_code", Util.errorCode("bad_code: código errado"))
        assertEquals("wrong_key", Util.errorCode("wrong_key: o aparelho pareado não é o do QR"))
        assertEquals("", Util.errorCode("aparelho não está por perto"))
        assertEquals("", Util.errorCode("Get \"https://x\": dial tcp: timeout"))
        assertEquals("", Util.errorCode(null))
        val busy = "port_busy: as portas 53317 a 53327 estão em uso por outro app (talvez o LocalSend aberto): listen tcp :53317: bind: address already in use"
        assertEquals("port_busy", Util.errorCode(busy))
        assertEquals(53317, Util.firstNumber(busy))
        assertEquals(null, Util.firstNumber("sem número"))
    }

    @Test
    fun pairing() {
        assertEquals("123456", Util.pairDigits(" 123 456 "))
        assertEquals("123456", Util.pairDigits("1234567"))
        assertTrue(Util.looksLikePairLink("https://share.example.com/#pair=123456&k=K"))
        assertFalse(Util.looksLikePairLink("123456"))
    }

    @Test
    fun relativePaths() {
        assertEquals("" to "a.jpg", Util.splitRelative("a.jpg"))
        assertEquals("fotos/2026" to "a.jpg", Util.splitRelative("fotos/2026/a.jpg"))
        assertEquals("fotos" to "a.jpg", Util.splitRelative("../fotos/./a.jpg"))
        assertEquals("" to "arquivo", Util.splitRelative("/"))
    }

    @Test
    fun sharedText() {
        assertNull(Util.sharedText(null, null))
        assertEquals("https://example.com", Util.sharedText("https://example.com", null))
        assertEquals("Título\nhttps://example.com", Util.sharedText("https://example.com", "Título"))
        assertEquals("Título https://example.com", Util.sharedText("Título https://example.com", "Título"))
        assertTrue(Util.isLink(" https://example.com/a?b=1 "))
        assertFalse(Util.isLink("veja https://example.com"))
    }

    @Test
    fun deviceNames() {
        assertEquals("Samsung SM-A515F", Util.deviceName("samsung", "SM-A515F"))
        assertEquals("Google Pixel 8", Util.deviceName("Google", "Pixel 8"))
        assertEquals("Motorola moto g54", Util.deviceName("motorola", "moto g54"))
        assertEquals("Xiaomi 13", Util.deviceName("Xiaomi", "Xiaomi 13"))
        assertEquals("Android", Util.deviceName("", ""))
    }
}
