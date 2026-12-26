package io.github.tossbox_app.tossbox

import org.json.JSONArray
import org.json.JSONObject

// Estado do núcleo como o app mostra. Os campos seguem o JSON do núcleo Go
// (os mesmos da API local do app de computador, /v1/...).

data class Device(
    val fingerprint: String,
    val alias: String,
    val model: String,
    val type: String,
    val ip: String,
    val port: Int,
    val route: String,
    val verified: Boolean,
    val favorite: Boolean,
    val autoAccept: Boolean,
    val paired: Boolean,
    val remote: Boolean,
) {
    /** Só pelo servidor (não está na rede local agora). */
    val viaServer: Boolean get() = route == "server"
}

data class FileInfo(val id: String, val name: String, val size: Long, val type: String, val path: String)

data class Peer(val fingerprint: String, val alias: String, val type: String, val model: String, val ip: String)

data class Transfer(
    val id: String,
    val direction: String,
    val peer: Peer,
    val state: String,
    val bytes: Long,
    val total: Long,
    val files: Int,
    val filesDone: Int,
    val current: String,
    val error: String,
    val text: Boolean,
    val received: List<FileInfo>,
    val path: String,
) {
    val incoming: Boolean get() = direction == "in"
    val finished: Boolean get() = state in FINISHED
    val fraction: Float get() = if (total > 0) (bytes.toFloat() / total).coerceIn(0f, 1f) else 0f

    companion object {
        val FINISHED = setOf("done", "failed", "canceled", "declined", "pin_required", "busy")
    }
}

data class Request(val id: String, val peer: Peer, val files: List<FileInfo>, val total: Long)

data class Message(val id: String, val peer: Peer, val text: String)

data class HistoryEntry(
    val id: String,
    val time: String,
    val direction: String,
    val peer: Peer,
    val files: List<FileInfo>,
    val text: String,
    val state: String,
)

data class PairedPeer(val id: String, val pub: String, val name: String, val kind: String, val online: Boolean)

data class ServerStatus(
    val enabled: Boolean,
    val address: String,
    val state: String,
    val member: Boolean,
    val paired: List<PairedPeer>,
    val error: String,
) {
    val connected: Boolean get() = state == "connected"

    companion object {
        val OFF = ServerStatus(false, "", "off", false, emptyList(), "")
    }
}

data class Settings(
    val name: String,
    val whoCanSend: String,
    val autoAccept: Boolean,
    val pin: String,
    val localSend: Boolean,
    val port: Int,
    val serverEnabled: Boolean,
    val serverAddress: String,
) {
    companion object {
        val EMPTY = Settings("", "everyone", false, "", true, 53317, false, "")
    }
}

data class Status(
    val version: String,
    val name: String,
    val fingerprint: String,
    val port: Int,
    val addresses: List<String>,
    val localSend: Boolean,
    val multicast: Boolean,
    val error: String,
    val receiving: Boolean,
    /** Porta configurada quando outro app a ocupava e [port] é a seguinte livre; 0 se não. */
    val preferredPort: Int = 0,
) {
    companion object {
        val EMPTY = Status("", "", "", 0, emptyList(), false, false, "", false)
    }
}

data class PairCode(val code: String, val expires: Long, val link: String, val qr: List<String>)

object Json {
    private fun JSONObject?.str(k: String) = this?.optString(k, "")?.takeIf { it != "null" } ?: ""

    private inline fun <T> JSONArray?.list(f: (JSONObject) -> T): List<T> {
        if (this == null) return emptyList()
        return (0 until length()).mapNotNull { optJSONObject(it)?.let(f) }
    }

    private fun strings(a: JSONArray?): List<String> =
        if (a == null) emptyList() else (0 until a.length()).map { a.optString(it) }

    fun device(o: JSONObject) = Device(
        fingerprint = o.str("fingerprint"), alias = o.str("alias"), model = o.str("device_model"),
        type = o.str("device_type"), ip = o.str("ip"), port = o.optInt("port"), route = o.str("route"),
        verified = o.optBoolean("verified"), favorite = o.optBoolean("favorite"),
        autoAccept = o.optBoolean("auto_accept"), paired = o.optBoolean("paired"), remote = o.optBoolean("remote"),
    )

    fun devices(s: String): List<Device> = JSONArray(s.ifBlank { "[]" }.let { if (it == "null") "[]" else it }).list(::device)

    fun file(o: JSONObject) = FileInfo(o.str("id"), o.str("name"), o.optLong("size"), o.str("type"), o.str("path"))

    fun peer(o: JSONObject?) = Peer(o.str("fingerprint"), o.str("alias"), o.str("device_type"), o.str("device_model"), o.str("ip"))

    fun transfer(o: JSONObject) = Transfer(
        id = o.str("id"), direction = o.str("direction"), peer = peer(o.optJSONObject("peer")), state = o.str("state"),
        bytes = o.optLong("bytes"), total = o.optLong("total"), files = o.optInt("files"),
        filesDone = o.optInt("files_done"), current = o.str("current"), error = o.str("error"),
        text = o.optBoolean("text"), received = o.optJSONArray("received").list(::file), path = o.str("path"),
    )

    fun transfer(s: String) = transfer(JSONObject(s))

    fun request(o: JSONObject) = Request(
        o.str("id"), peer(o.optJSONObject("peer")), o.optJSONArray("files").list(::file), o.optLong("total"),
    )

    fun request(s: String) = request(JSONObject(s))

    fun message(s: String): Message {
        val o = JSONObject(s)
        return Message(o.str("id"), peer(o.optJSONObject("peer")), o.str("text"))
    }

    fun history(o: JSONObject) = HistoryEntry(
        o.str("id"), o.str("time"), o.str("direction"), peer(o.optJSONObject("peer")),
        o.optJSONArray("files").list(::file), o.str("text"), o.str("state"),
    )

    fun paired(o: JSONObject) = PairedPeer(o.str("id"), o.str("pub"), o.str("name"), o.str("kind"), o.optBoolean("online"))

    fun server(o: JSONObject) = ServerStatus(
        enabled = o.optBoolean("enabled"), address = o.str("address"), state = o.str("state"),
        member = o.optBoolean("member"), paired = o.optJSONArray("paired").list(::paired), error = o.str("error"),
    )

    fun server(s: String) = server(JSONObject(s))

    fun settings(o: JSONObject): Settings {
        val d = o.optJSONObject("device")
        val r = o.optJSONObject("receive")
        val n = o.optJSONObject("network")
        val sv = o.optJSONObject("server")
        return Settings(
            name = d.str("name"), whoCanSend = r.str("who_can_send").ifEmpty { "everyone" },
            autoAccept = r?.optBoolean("auto_accept") ?: false, pin = r.str("pin"),
            localSend = n?.optBoolean("localsend", true) ?: true, port = n?.optInt("port", 53317) ?: 53317,
            serverEnabled = sv?.optBoolean("enabled") ?: false, serverAddress = sv.str("address"),
        )
    }

    fun settings(s: String) = settings(JSONObject(s))

    fun status(o: JSONObject) = Status(
        version = o.str("version"), name = o.str("name"), fingerprint = o.str("fingerprint"), port = o.optInt("port"),
        addresses = strings(o.optJSONArray("addresses")), localSend = o.optBoolean("localsend"),
        multicast = o.optBoolean("multicast"), error = o.str("error"), receiving = o.optBoolean("receiving"),
        preferredPort = o.optInt("preferred_port"),
    )

    fun status(s: String) = status(JSONObject(s))

    fun pairCode(s: String): PairCode {
        val o = JSONObject(s)
        return PairCode(o.str("code"), o.optLong("expires"), o.str("link"), strings(o.optJSONArray("qr")))
    }

    fun pairedPeer(s: String) = paired(JSONObject(s))

    /** Estado completo (Node.snapshot()). */
    fun snapshot(s: String, base: UiState = UiState()): UiState {
        val o = JSONObject(s)
        return base.copy(
            status = o.optJSONObject("status")?.let(::status) ?: base.status,
            settings = o.optJSONObject("config")?.let(::settings) ?: base.settings,
            devices = o.optJSONArray("devices").list(::device),
            server = o.optJSONObject("server")?.let(::server) ?: base.server,
            transfers = o.optJSONArray("transfers").list(::transfer).associateBy { it.id },
            requests = o.optJSONArray("requests").list(::request),
            history = o.optJSONArray("history").list(::history),
        )
    }

    /** Ajustes que a tela muda, no formato parcial do núcleo (PUT /v1/config). */
    fun settingsPatch(s: Settings): String = JSONObject()
        .put("device", JSONObject().put("name", s.name))
        .put("receive", JSONObject().put("who_can_send", s.whoCanSend).put("auto_accept", s.autoAccept).put("pin", s.pin))
        .put("network", JSONObject().put("localsend", s.localSend))
        .toString()

    fun stringList(items: List<String>): String = JSONArray(items).toString()
}

data class UiState(
    val started: Boolean = false,
    val startError: String = "",
    val status: Status = Status.EMPTY,
    val settings: Settings = Settings.EMPTY,
    val devices: List<Device> = emptyList(),
    val server: ServerStatus = ServerStatus.OFF,
    val transfers: Map<String, Transfer> = emptyMap(),
    val requests: List<Request> = emptyList(),
    val messages: List<Message> = emptyList(),
    val history: List<HistoryEntry> = emptyList(),
    val scanning: Boolean = false,
) {
    /** Aplica um evento do núcleo. */
    fun reduce(kind: String, data: String): UiState = when (kind) {
        "status" -> copy(status = Json.status(data))
        "config" -> copy(settings = Json.settings(data))
        "devices" -> copy(devices = Json.devices(data))
        "server" -> copy(server = Json.server(data))
        "transfer" -> Json.transfer(data).let { copy(transfers = transfers + (it.id to it)) }
        "request" -> Json.request(data).let { r -> copy(requests = requests.filter { it.id != r.id } + r) }
        "request_closed" -> {
            val id = org.json.JSONObject(data).optString("id")
            copy(requests = requests.filter { it.id != id })
        }
        "message" -> copy(messages = messages + Json.message(data))
        "history" -> copy(history = listOf(Json.history(JSONObject(data))) + history.filter { it.id != JSONObject(data).optString("id") })
        "history_cleared" -> copy(history = emptyList())
        "scanning" -> copy(scanning = data.trim() == "true")
        else -> this
    }

    val activeTransfers: List<Transfer> get() = transfers.values.filter { !it.finished }
}
