package io.github.tossbox_app.tossbox

import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.wifi.WifiManager
import android.os.Build
import android.os.IBinder
import android.util.Log
import androidx.core.app.ServiceCompat
import androidx.core.content.ContextCompat
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch

/**
 * Serviço em primeiro plano: mantém o núcleo no ar enquanto o recebimento
 * está ligado (ou um envio está em andamento), com a notificação fixa e o
 * MulticastLock, sem o qual o Android descarta os anúncios do LocalSend.
 */
class ReceiveService : Service() {
    companion object {
        private const val TAG = "Tossbox"

        /** Liga o serviço (chame com o app visível: o Android não deixa começar em segundo plano). */
        fun start(ctx: Context) {
            try {
                ContextCompat.startForegroundService(ctx, Intent(ctx, ReceiveService::class.java))
            } catch (e: Exception) {
                Log.w(TAG, "serviço: ${e.message}")
            }
        }

        fun needed(s: UiState) = s.status.receiving || s.activeTransfers.isNotEmpty()

        /** Chamado a cada mudança: só desliga (ligar fica com a tela). */
        fun sync(ctx: Context, s: UiState) {
            if (!needed(s)) ctx.stopService(Intent(ctx, ReceiveService::class.java))
        }
    }

    private var multicast: WifiManager.MulticastLock? = null
    private var wifi: WifiManager.WifiLock? = null
    private var job: Job? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        Core.start(this)
        val type = if (Build.VERSION.SDK_INT >= 29) ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE else 0
        ServiceCompat.startForeground(this, Notifier.ID_SERVICE, Notifier.service(this, Core.state.value), type)
        val wm = applicationContext.getSystemService(WifiManager::class.java)
        multicast = wm?.createMulticastLock("tossbox")?.apply { setReferenceCounted(false); acquire() }
        @Suppress("DEPRECATION")
        wifi = wm?.createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "tossbox")?.apply { setReferenceCounted(false); acquire() }
        // O Android só entrega multicast com o lock: anuncia de novo agora que ele existe.
        Core.scope.launch { Core.refresh() }
        job = Core.scope.launch {
            var last = ""
            Core.state.collectLatest { s ->
                val key = "${s.status.name}|${s.status.addresses}|${s.status.receiving}"
                if (key != last) {
                    last = key
                    ServiceCompat.startForeground(this@ReceiveService, Notifier.ID_SERVICE, Notifier.service(this@ReceiveService, s), type)
                }
                if (!needed(s)) {
                    // Um envio que acabou de começar ainda pode não ter aparecido no estado.
                    delay(3000)
                    if (!needed(Core.state.value)) stopSelf()
                }
            }
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int = START_STICKY

    override fun onDestroy() {
        job?.cancel()
        multicast?.release()
        wifi?.release()
        super.onDestroy()
    }
}
