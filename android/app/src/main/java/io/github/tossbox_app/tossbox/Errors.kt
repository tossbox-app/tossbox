package io.github.tossbox_app.tossbox

import android.content.Context

/** Mensagens de erro do núcleo no idioma do aparelho. */
object Errors {
    /** Erro de uma chamada (pareamento, servidor...). */
    fun call(ctx: Context, e: Throwable): String {
        val msg = e.message.orEmpty()
        val res = when (Util.errorCode(msg)) {
            "bad_code" -> R.string.err_bad_code
            "too_many" -> R.string.err_too_many
            "not_member" -> R.string.err_not_member
            "not_paired" -> R.string.err_not_paired
            "offline" -> R.string.err_offline
            "unavailable" -> R.string.err_unavailable
            "wrong_key" -> R.string.err_wrong_key
            "bad_link" -> R.string.err_bad_link
            else -> 0
        }
        return if (res != 0) ctx.getString(res) else msg.ifEmpty { ctx.getString(R.string.failed) }
    }

    /** Erro ao ligar a rede local (status.error ou a exceção do start). */
    fun start(ctx: Context, raw: String): String {
        val msg = raw.trim().removePrefix("rede local:").trim()
        return when (Util.errorCode(msg)) {
            "port_busy" -> ctx.getString(R.string.err_port_busy, Util.firstNumber(msg) ?: 53317)
            else -> ctx.getString(R.string.start_error, msg)
        }
    }

    /** Campo "error" de uma transferência. */
    fun transfer(ctx: Context, code: String): String = when (code) {
        "" -> ""
        "pin_required" -> ctx.getString(R.string.pin_needed)
        "pin_invalid" -> ctx.getString(R.string.pin_wrong)
        "too_many_attempts" -> ctx.getString(R.string.err_too_many)
        "canceled_by_sender" -> ctx.getString(R.string.canceled_by_sender)
        "canceled_by_receiver" -> ctx.getString(R.string.canceled_by_receiver)
        "timeout" -> ctx.getString(R.string.timeout)
        else -> code
    }
}
