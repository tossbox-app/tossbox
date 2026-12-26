package io.github.tossbox_app.tossbox

import java.util.Locale

/** Funções puras (testadas na JVM, sem Android). */
object Util {
    /** Tamanho legível: 0 B, 12 KB, 3,4 MB, 1,2 GB (vírgula em português). */
    fun size(bytes: Long, locale: Locale = Locale.getDefault()): String {
        if (bytes < 1000) return "$bytes B"
        val units = listOf("KB", "MB", "GB", "TB")
        var v = bytes.toDouble()
        var i = -1
        while (v >= 1000 && i < units.size - 1) {
            v /= 1000
            i++
        }
        val s = if (v >= 100 || i == 0) String.format(locale, "%.0f", v) else String.format(locale, "%.1f", v)
        return "$s ${units[i]}"
    }

    /**
     * Código de erro do núcleo: "bad_code: …" → "bad_code". Erros sem código
     * (mensagens do núcleo em português) dão "".
     */
    fun errorCode(message: String?): String {
        val m = message?.trim().orEmpty()
        val head = m.substringBefore(':', "")
        return if (head.isNotEmpty() && head.all { it.isLowerCase() || it == '_' }) head else ""
    }

    /** Primeiro número inteiro do texto (a porta numa mensagem de erro). */
    fun firstNumber(s: String): Int? = Regex("\\d+").find(s)?.value?.toIntOrNull()

    /** Texto de um link de pareamento sem o código (o que ainda vale mostrar). */
    fun looksLikePairLink(s: String): Boolean {
        val t = s.trim()
        return (t.startsWith("https://") || t.startsWith("http://")) && t.contains("#pair=")
    }

    /** Só dígitos, no máximo 6 (código de pareamento). */
    fun pairDigits(s: String): String = s.filter { it.isDigit() }.take(6)

    /**
     * Nome seguro para um arquivo recebido e a subpasta dele dentro de
     * Download/Tossbox, a partir do caminho relativo à pasta de recebimento.
     * "fotos/2026/a.jpg" → ("fotos/2026", "a.jpg").
     */
    fun splitRelative(rel: String): Pair<String, String> {
        val parts = rel.replace('\\', '/').split('/').map { it.trim() }
            .filter { it.isNotEmpty() && it != "." && it != ".." }
        if (parts.isEmpty()) return "" to "arquivo"
        return parts.dropLast(1).joinToString("/") to parts.last()
    }

    /** Texto de um ACTION_SEND: o texto, ou o assunto + link quando vêm separados. */
    fun sharedText(text: String?, subject: String?): String? {
        val t = text?.trim().orEmpty()
        val s = subject?.trim().orEmpty()
        return when {
            t.isEmpty() && s.isEmpty() -> null
            t.isEmpty() -> s
            s.isEmpty() || t.contains(s) -> t
            else -> "$s\n$t"
        }
    }

    /** O texto é só um link (para oferecer "Abrir"). */
    fun isLink(text: String): Boolean {
        val t = text.trim()
        return !t.contains(' ') && !t.contains('\n') && (t.startsWith("https://") || t.startsWith("http://"))
    }

    /** Nome do aparelho a partir do fabricante e modelo do Android. */
    fun deviceName(manufacturer: String, model: String): String {
        val man = manufacturer.trim().replaceFirstChar { it.titlecase(Locale.ROOT) }
        val mod = model.trim()
        val name = if (mod.startsWith(man, ignoreCase = true) || man.isEmpty()) mod else "$man $mod"
        return name.ifBlank { "Android" }.take(64)
    }
}
