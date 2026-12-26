package io.github.tossbox_app.tossbox

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat

/** Notificações: recebimento ligado, pedidos, progresso e mensagens. */
object Notifier {
    const val CH_SERVICE = "service"
    const val CH_REQUEST = "request"
    const val CH_PROGRESS = "progress"
    const val CH_DONE = "done"
    const val ID_SERVICE = 1

    private val shownDone = mutableSetOf<String>()
    private val lastPost = mutableMapOf<String, Long>()
    private val main = android.os.Handler(android.os.Looper.getMainLooper())

    // O Android descarta atualizações rápidas demais (inclusive a última):
    // o progresso sai no máximo uma vez por segundo e o fim, um pouco depois.
    @Synchronized
    private fun throttled(id: String): Boolean {
        val now = android.os.SystemClock.elapsedRealtime()
        if (now - (lastPost[id] ?: 0L) < 1000) return true
        lastPost[id] = now
        return false
    }

    @Synchronized
    private fun finalDelay(id: String): Long {
        val since = android.os.SystemClock.elapsedRealtime() - (lastPost.remove(id) ?: 0L)
        return (1100 - since).coerceIn(0, 1100)
    }

    fun init(ctx: Context) {
        if (Build.VERSION.SDK_INT < 26) return
        val nm = ctx.getSystemService(NotificationManager::class.java)
        nm.createNotificationChannels(
            listOf(
                NotificationChannel(CH_SERVICE, ctx.getString(R.string.ch_service), NotificationManager.IMPORTANCE_MIN),
                NotificationChannel(CH_REQUEST, ctx.getString(R.string.ch_request), NotificationManager.IMPORTANCE_HIGH),
                NotificationChannel(CH_PROGRESS, ctx.getString(R.string.ch_progress), NotificationManager.IMPORTANCE_LOW),
                NotificationChannel(CH_DONE, ctx.getString(R.string.ch_done), NotificationManager.IMPORTANCE_DEFAULT),
            ),
        )
    }

    private fun allowed(ctx: Context) = Build.VERSION.SDK_INT < 33 ||
        ContextCompat.checkSelfPermission(ctx, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED

    private fun openApp(ctx: Context, extra: String? = null, value: String? = null): PendingIntent {
        val i = Intent(ctx, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
        if (extra != null) i.putExtra(extra, value)
        return PendingIntent.getActivity(ctx, (extra + value).hashCode(), i, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }

    private fun action(ctx: Context, act: String, id: String): PendingIntent {
        val i = Intent(ctx, ActionReceiver::class.java).setAction(act).putExtra(ActionReceiver.EXTRA_ID, id)
        return PendingIntent.getBroadcast(ctx, (act + id).hashCode(), i, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }

    private fun notifyId(id: String) = 1000 + (id.hashCode() and 0xfffff)

    @Suppress("MissingPermission")
    private fun post(ctx: Context, id: Int, b: NotificationCompat.Builder) {
        if (allowed(ctx)) NotificationManagerCompat.from(ctx).notify(id, b.build())
    }

    fun cancel(ctx: Context, id: String) = NotificationManagerCompat.from(ctx).cancel(notifyId(id))

    fun service(ctx: Context, s: UiState): android.app.Notification {
        val addr = s.status.addresses.firstOrNull()
        val text = if (addr != null) ctx.getString(R.string.service_text_addr, s.status.name, addr)
        else ctx.getString(R.string.service_text, s.status.name)
        return NotificationCompat.Builder(ctx, CH_SERVICE)
            .setSmallIcon(R.drawable.ic_stat_tossbox)
            .setContentTitle(ctx.getString(R.string.service_title))
            .setContentText(text)
            .setOngoing(true)
            .setShowWhen(false)
            .setContentIntent(openApp(ctx))
            .addAction(0, ctx.getString(R.string.service_stop), action(ctx, ActionReceiver.STOP, ""))
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
            .build()
    }

    fun request(ctx: Context, r: Request) {
        val who = r.peer.alias.ifEmpty { "?" }
        val what = if (r.files.size == 1) r.files[0].name else ctx.getString(R.string.n_files, r.files.size)
        val b = NotificationCompat.Builder(ctx, CH_REQUEST)
            .setSmallIcon(R.drawable.ic_stat_tossbox)
            .setContentTitle(ctx.getString(R.string.request_title, who))
            .setContentText("$what · ${Util.size(r.total)}")
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setCategory(NotificationCompat.CATEGORY_MESSAGE)
            .setAutoCancel(true)
            .setContentIntent(openApp(ctx, MainActivity.EXTRA_REQUEST, r.id))
            .addAction(0, ctx.getString(R.string.accept), action(ctx, ActionReceiver.ACCEPT, r.id))
            .addAction(0, ctx.getString(R.string.decline), action(ctx, ActionReceiver.DECLINE, r.id))
        post(ctx, notifyId(r.id), b)
    }

    fun cancelRequest(ctx: Context, id: String) {
        // O pedido virou transferência: a notificação de progresso usa o mesmo número.
        if (Core.transfer(id)?.state != "running") cancel(ctx, id)
    }

    fun message(ctx: Context, m: Message) {
        val b = NotificationCompat.Builder(ctx, CH_DONE)
            .setSmallIcon(R.drawable.ic_stat_tossbox)
            .setContentTitle(ctx.getString(R.string.message_from, m.peer.alias))
            .setContentText(m.text)
            .setStyle(NotificationCompat.BigTextStyle().bigText(m.text))
            .setAutoCancel(true)
            .setContentIntent(openApp(ctx, MainActivity.EXTRA_MESSAGE, m.id))
            .addAction(0, ctx.getString(R.string.copy), action(ctx, ActionReceiver.COPY, m.id))
        post(ctx, notifyId(m.id), b)
    }

    fun transfer(ctx: Context, t: Transfer) {
        val nid = notifyId(t.id)
        val who = t.peer.alias
        when {
            t.state == "running" -> {
                if (throttled(t.id)) return
                val title = if (t.incoming) ctx.getString(R.string.receiving_from, who) else ctx.getString(R.string.sending_to, who)
                val b = NotificationCompat.Builder(ctx, CH_PROGRESS)
                    .setSmallIcon(R.drawable.ic_stat_tossbox)
                    .setContentTitle(title)
                    .setContentText("${t.current} · ${Util.size(t.bytes)} / ${Util.size(t.total)}")
                    .setProgress(1000, (t.fraction * 1000).toInt(), t.total <= 0)
                    .setOngoing(true)
                    .setOnlyAlertOnce(true)
                    .setSilent(true)
                    .setContentIntent(openApp(ctx))
                    .addAction(0, ctx.getString(R.string.cancel), action(ctx, ActionReceiver.CANCEL, t.id))
                post(ctx, nid, b)
            }
            t.finished -> {
                if (!shownDone.add(t.id + t.state)) return
                val wait = finalDelay(t.id)
                // Recusado aqui ou enviado com sucesso: a tela já mostra, sem notificação.
                if ((t.state == "declined" && t.incoming) || (t.state == "done" && !t.incoming)) {
                    main.postDelayed({ cancel(ctx, t.id) }, wait)
                    return
                }
                val title = when (t.state) {
                    "done" -> if (t.incoming) ctx.getString(R.string.received_from, who) else ctx.getString(R.string.sent_to, who)
                    "declined" -> ctx.getString(R.string.declined_by, who)
                    "canceled" -> ctx.getString(R.string.canceled)
                    "pin_required" -> ctx.getString(R.string.pin_needed_title)
                    "busy" -> ctx.getString(R.string.busy, who)
                    else -> ctx.getString(R.string.failed)
                }
                val text = if (t.incoming && t.state == "done") {
                    if (t.received.size == 1) t.received[0].name else ctx.getString(R.string.n_files, t.received.size)
                } else Errors.transfer(ctx, t.error)
                val b = NotificationCompat.Builder(ctx, if (t.incoming) CH_DONE else CH_PROGRESS)
                    .setSmallIcon(R.drawable.ic_stat_tossbox)
                    .setContentTitle(title)
                    .setContentText(text)
                    .setAutoCancel(true)
                    .setContentIntent(openApp(ctx))
                main.postDelayed({ post(ctx, nid, b) }, wait)
            }
        }
    }
}
