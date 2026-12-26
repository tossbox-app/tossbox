package io.github.tossbox_app.tossbox

import android.content.Context
import android.os.Build
import android.provider.Settings as SysSettings
import android.util.Log
import io.github.tossbox_app.tbcore.Listener
import io.github.tossbox_app.tbcore.Node
import io.github.tossbox_app.tbcore.Tbcore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.io.File

/**
 * O núcleo Go (o mesmo do tossboxd) rodando dentro do app. Um só por
 * processo; o serviço em primeiro plano mantém o processo vivo enquanto o
 * recebimento está ligado.
 */
object Core {
    private const val TAG = "Tossbox"

    private var node: Node? = null
    private lateinit var app: Context
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private val _state = MutableStateFlow(UiState())
    val state: StateFlow<UiState> = _state

    /** Pasta onde o núcleo grava o que chega (partes para retomar ficam aqui). */
    lateinit var receiveDir: File
        private set

    val coreVersion: String get() = Tbcore.coreVersion()

    @Synchronized
    fun start(ctx: Context) {
        if (node != null) return
        app = ctx.applicationContext
        receiveDir = File(app.filesDir, "incoming").apply { mkdirs() }
        val o = Tbcore.newOptions().apply {
            configDir = File(app.filesDir, "config").path
            dataDir = File(app.filesDir, "data").path
            receiveDir = this@Core.receiveDir.path
            name = defaultName(app)
            model = Build.MODEL ?: "Android"
        }
        try {
            val n = Tbcore.open(o)
            node = n
            Notifier.init(app)
            n.start(object : Listener {
                override fun onEvent(kind: String, data: String) = handle(kind, data)
            })
            _state.update { Json.snapshot(n.snapshot(), it).copy(started = true, startError = "") }
        } catch (e: Exception) {
            // A rede local pode falhar (porta ocupada por outro app); o núcleo segue no ar.
            Log.w(TAG, "start: ${e.message}")
            node?.let { n -> _state.update { Json.snapshot(n.snapshot(), it).copy(started = true, startError = e.message ?: "") } }
                ?: _state.update { it.copy(startError = e.message ?: "erro") }
        }
        scope.launch { Saver.sweep(app, receiveDir) }
    }

    private fun defaultName(ctx: Context): String {
        val n = try {
            SysSettings.Global.getString(ctx.contentResolver, SysSettings.Global.DEVICE_NAME)
        } catch (_: Exception) {
            null
        }
        return n?.takeIf { it.isNotBlank() }?.take(64) ?: Util.deviceName(Build.MANUFACTURER ?: "", Build.MODEL ?: "")
    }

    private fun handle(kind: String, data: String) {
        val before = _state.value
        val after = try {
            before.reduce(kind, data)
        } catch (e: Exception) {
            Log.w(TAG, "evento $kind: ${e.message}")
            return
        }
        _state.value = after
        when (kind) {
            "transfer" -> {
                val t = Json.transfer(data)
                if (t.incoming && t.finished && t.received.isNotEmpty()) {
                    scope.launch { Saver.saveTransfer(app, receiveDir, t) }
                }
                if (!t.incoming && t.finished) Sender.finished(t.id)
                Notifier.transfer(app, t)
            }
            "request" -> Notifier.request(app, Json.request(data))
            "request_closed" -> Notifier.cancelRequest(app, org.json.JSONObject(data).optString("id"))
            "message" -> Notifier.message(app, Json.message(data))
            "config", "status" -> ReceiveService.sync(app, after)
        }
    }

    fun dismissMessage(id: String) = _state.update { s -> s.copy(messages = s.messages.filter { it.id != id }) }

    private fun n(): Node = node ?: error("núcleo parado")

    // As chamadas abaixo usam a rede: chame fora da thread principal.
    fun refresh() = node?.refresh()
    fun probe(addr: String): Device = Json.device(org.json.JSONObject(n().probe(addr)))
    fun setReceiving(on: Boolean) = n().setReceiving(on)
    fun saveSettings(s: Settings) = n().setConfig(Json.settingsPatch(s))
    fun setFavorite(fp: String, favorite: Boolean, auto: Boolean) = n().setFavorite(fp, favorite, auto)
    fun send(fp: String, paths: List<String>, text: String?, pin: String = ""): String =
        n().send(fp, Json.stringList(paths), text ?: "", text != null, pin)
    fun retryWithPin(id: String, pin: String): String = n().retryWithPIN(id, pin)
    fun cancel(id: String) = n().cancel(id)
    fun decide(id: String, accept: Boolean, always: Boolean = false) = n().decide(id, accept, "", always)
    fun clearHistory() = n().clearHistory()
    fun joinServer(address: String, invite: String) = n().joinServer(address, invite)
    fun leaveServer() = n().leaveServer()
    fun pairCreate(): PairCode = Json.pairCode(n().pairCreate())
    fun pairClaim(code: String): PairedPeer = Json.pairedPeer(n().pairClaim(code))
    fun pairLink(link: String): PairedPeer = Json.pairedPeer(n().pairLink(link))
    fun unpair(id: String) = n().unpair(id)

    fun transfer(id: String): Transfer? = _state.value.transfers[id]

    fun registerFile(path: String, fd: Int, size: Long) = Tbcore.registerFile(path, fd.toLong(), size)
    fun releaseFile(path: String) = Tbcore.releaseFile(path)
}
