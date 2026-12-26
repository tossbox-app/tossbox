package io.github.tossbox_app.tossbox

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import java.io.File
import java.util.UUID

/**
 * Prepara os arquivos escolhidos (endereços content://) para o núcleo, que
 * envia por caminho de arquivo. Sem copiar: o app abre cada arquivo e
 * entrega o descritor ao núcleo sob um caminho inventado que termina no nome
 * do arquivo (Core.registerFile). Se o provedor não der um arquivo de
 * verdade (um "pipe"), o app copia para o cache. Tudo some quando o envio
 * termina.
 */
object Sender {
    class Batch(val dir: File, val paths: List<String>, private val registered: List<String>) {
        fun close() {
            registered.forEach { Core.releaseFile(it) }
            dir.deleteRecursively()
        }
    }

    private val pending = mutableMapOf<String, Batch>()

    fun prepare(ctx: Context, uris: List<Uri>): Batch {
        val dir = File(ctx.cacheDir, "send/" + UUID.randomUUID().toString())
        val paths = mutableListOf<String>()
        val registered = mutableListOf<String>()
        val used = mutableSetOf<String>()
        try {
            for (uri in uris) {
                if (uri.scheme == "file") {
                    uri.path?.let { paths += it }
                    continue
                }
                val name = displayName(ctx, uri)
                // Dois arquivos com o mesmo nome: cada um na sua subpasta.
                val holder = if (used.add(name)) dir else File(dir, paths.size.toString())
                val target = File(holder, name)
                val pfd = ctx.contentResolver.openFileDescriptor(uri, "r") ?: continue
                pfd.use {
                    if (it.statSize >= 0) {
                        Core.registerFile(target.path, it.fd, it.statSize)
                        registered += target.path
                    } else {
                        holder.mkdirs()
                        ctx.contentResolver.openInputStream(uri)?.use { input ->
                            target.outputStream().use { out -> input.copyTo(out, 256 * 1024) }
                        } ?: return@use
                    }
                    paths += target.path
                }
            }
        } catch (e: Exception) {
            Batch(dir, paths, registered).close()
            throw e
        }
        return Batch(dir, paths, registered)
    }

    private fun displayName(ctx: Context, uri: Uri): String {
        var name: String? = null
        try {
            ctx.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
                if (c.moveToFirst()) name = c.getString(0)
            }
        } catch (_: Exception) {
        }
        val n = (name ?: uri.lastPathSegment ?: "arquivo").substringAfterLast('/')
            .replace(Regex("[\\u0000-\\u001f]"), "").trim()
        return n.ifEmpty { "arquivo" }.take(200)
    }

    /** O núcleo aceitou o envio: guarda os arquivos até ele terminar. */
    @Synchronized
    fun started(id: String, b: Batch) {
        val t = Core.transfer(id)
        if (t != null && t.finished && t.state != "pin_required") b.close() else pending[id] = b
    }

    @Synchronized
    fun finished(id: String) {
        // Um envio que parou pedindo PIN pode ser repetido: guarda até a nova tentativa.
        if (Core.transfer(id)?.state == "pin_required") return
        pending.remove(id)?.close()
    }

    /** A nova tentativa (com PIN) usa os mesmos arquivos. */
    @Synchronized
    fun moved(old: String, new: String) {
        pending.remove(old)?.let { pending[new] = it }
    }

    @Synchronized
    fun drop(id: String) {
        pending.remove(id)?.close()
    }
}
