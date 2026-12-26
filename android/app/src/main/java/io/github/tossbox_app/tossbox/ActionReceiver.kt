package io.github.tossbox_app.tossbox

import android.content.BroadcastReceiver
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import kotlinx.coroutines.launch

/** Botões das notificações: aceitar, recusar, cancelar, copiar, parar de receber. */
class ActionReceiver : BroadcastReceiver() {
    companion object {
        const val ACCEPT = "io.github.tossbox_app.tossbox.ACCEPT"
        const val DECLINE = "io.github.tossbox_app.tossbox.DECLINE"
        const val CANCEL = "io.github.tossbox_app.tossbox.CANCEL"
        const val COPY = "io.github.tossbox_app.tossbox.COPY"
        const val STOP = "io.github.tossbox_app.tossbox.STOP"
        const val EXTRA_ID = "id"
    }

    override fun onReceive(ctx: Context, intent: Intent) {
        val id = intent.getStringExtra(EXTRA_ID).orEmpty()
        Core.start(ctx)
        val done = goAsync()
        Core.scope.launch {
            try {
                when (intent.action) {
                    ACCEPT -> Core.decide(id, true)
                    DECLINE -> Core.decide(id, false).also { Notifier.cancel(ctx, id) }
                    CANCEL -> Core.cancel(id)
                    COPY -> {
                        Core.state.value.messages.firstOrNull { it.id == id }?.let { m ->
                            val cm = ctx.getSystemService(ClipboardManager::class.java)
                            cm.setPrimaryClip(ClipData.newPlainText("Tossbox", m.text))
                        }
                        Notifier.cancel(ctx, id)
                    }
                    STOP -> Core.setReceiving(false)
                }
            } catch (_: Exception) {
            } finally {
                done.finish()
            }
        }
    }
}
