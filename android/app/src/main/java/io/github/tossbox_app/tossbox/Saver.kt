package io.github.tossbox_app.tossbox

import android.content.ContentValues
import android.content.Context
import android.media.MediaScannerConnection
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.util.Log
import android.webkit.MimeTypeMap
import java.io.File
import kotlin.coroutines.resume
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * Leva o que chegou para Download/Tossbox. O núcleo grava numa pasta do app
 * (assim as partes ".tossbox-part" ficam guardadas para retomar); quando um
 * arquivo termina, ele vai para a pasta pública de downloads pelo MediaStore.
 */
object Saver {
    private const val TAG = "Tossbox"
    const val FOLDER = "Tossbox"
    private val lock = Mutex()

    private fun prefs(ctx: Context) = ctx.getSharedPreferences("saved", Context.MODE_PRIVATE)

    /** Endereço (content://) de um arquivo recebido, pelo caminho que o núcleo informou. */
    fun uriFor(ctx: Context, path: String): Uri? = prefs(ctx).getString(path, null)?.let(Uri::parse)

    suspend fun saveTransfer(ctx: Context, dir: File, t: Transfer) = lock.withLock {
        for (f in t.received) {
            val file = File(f.path)
            if (file.isFile && file.canonicalPath.startsWith(dir.canonicalPath + File.separator)) save(ctx, dir, file)
        }
    }

    /** Arquivos terminados que ficaram na pasta do app (o app fechou antes de movê-los). */
    suspend fun sweep(ctx: Context, dir: File) = lock.withLock {
        dir.walkTopDown()
            .onEnter { it == dir || !it.name.startsWith(".") }
            .filter { it.isFile && !it.name.startsWith(".") }
            .toList()
            .forEach { save(ctx, dir, it) }
    }

    private suspend fun save(ctx: Context, dir: File, file: File) {
        val rel = file.relativeTo(dir).path
        val (sub, name) = Util.splitRelative(rel)
        val mime = MimeTypeMap.getSingleton().getMimeTypeFromExtension(file.extension.lowercase()) ?: "application/octet-stream"
        val uri = try {
            if (Build.VERSION.SDK_INT >= 29) toMediaStore(ctx, file, sub, name, mime) else toPublicFolder(ctx, file, sub, name, mime)
        } catch (e: Exception) {
            Log.w(TAG, "salvar ${file.name}: ${e.message}")
            null
        } ?: return
        prefs(ctx).edit().putString(file.path, uri.toString()).apply()
        file.delete()
        // Pastas vazias que sobraram de um envio de pasta.
        var p = file.parentFile
        while (p != null && p != dir && p.list()?.isEmpty() == true) {
            p.delete()
            p = p.parentFile
        }
    }

    private fun toMediaStore(ctx: Context, file: File, sub: String, name: String, mime: String): Uri? {
        val cr = ctx.contentResolver
        val rel = listOf(Environment.DIRECTORY_DOWNLOADS, FOLDER, sub).filter { it.isNotEmpty() }.joinToString("/") + "/"
        val values = ContentValues().apply {
            put(MediaStore.Downloads.DISPLAY_NAME, name)
            put(MediaStore.Downloads.MIME_TYPE, mime)
            put(MediaStore.Downloads.RELATIVE_PATH, rel)
            put(MediaStore.Downloads.IS_PENDING, 1)
        }
        val uri = cr.insert(MediaStore.Downloads.getContentUri(MediaStore.VOLUME_EXTERNAL_PRIMARY), values) ?: return null
        try {
            cr.openOutputStream(uri)!!.use { out -> file.inputStream().use { it.copyTo(out, 256 * 1024) } }
            cr.update(uri, ContentValues().apply { put(MediaStore.Downloads.IS_PENDING, 0) }, null, null)
        } catch (e: Exception) {
            cr.delete(uri, null, null)
            throw e
        }
        return uri
    }

    /** Android 8 e 9: pasta pública com a permissão de armazenamento. */
    @Suppress("DEPRECATION")
    private suspend fun toPublicFolder(ctx: Context, file: File, sub: String, name: String, mime: String): Uri? {
        val base = File(Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS), FOLDER)
        val target = unique(File(if (sub.isEmpty()) base else File(base, sub), name))
        target.parentFile?.mkdirs()
        if (!file.renameTo(target)) {
            file.copyTo(target)
        }
        return suspendCancellableCoroutine { c ->
            MediaScannerConnection.scanFile(ctx, arrayOf(target.path), arrayOf(mime)) { _, uri -> c.resume(uri) }
        }
    }

    private fun unique(f: File): File {
        if (!f.exists()) return f
        val stem = f.nameWithoutExtension
        val ext = if (f.extension.isEmpty()) "" else "." + f.extension
        var i = 1
        while (true) {
            val c = File(f.parentFile, "$stem ($i)$ext")
            if (!c.exists()) return c
            i++
        }
    }
}
