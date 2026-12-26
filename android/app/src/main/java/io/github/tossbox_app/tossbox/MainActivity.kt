package io.github.tossbox_app.tossbox

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.core.content.ContextCompat
import androidx.core.content.IntentCompat
import androidx.lifecycle.lifecycleScope
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** O que veio do menu Compartilhar e ainda não foi enviado. */
data class Share(val uris: List<Uri>, val text: String?) {
    val count: Int get() = if (uris.isNotEmpty()) uris.size else 1
}

class MainActivity : ComponentActivity() {
    companion object {
        const val EXTRA_REQUEST = "request"
        const val EXTRA_MESSAGE = "message"
    }

    var share by mutableStateOf<Share?>(null)
    var toast by mutableStateOf<String?>(null)
    private var pickTarget: Device? = null

    private val pickFiles = registerForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris ->
        pickTarget?.let { d -> if (uris.isNotEmpty()) sendTo(d, Share(uris, null)) }
    }
    private val pickMedia = registerForActivityResult(ActivityResultContracts.PickMultipleVisualMedia()) { uris ->
        pickTarget?.let { d -> if (uris.isNotEmpty()) sendTo(d, Share(uris, null)) }
    }
    private var onScan: ((String) -> Unit)? = null
    private val scan = registerForActivityResult(ScanContract()) { r -> r.contents?.let { onScan?.invoke(it) } }
    private val askPermissions = registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) {}

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        readIntent(intent)
        askFirstPermissions()
        setContent { TossboxTheme { App(this) } }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        readIntent(intent)
    }

    override fun onStart() {
        super.onStart()
        // Recebimento ligado: o serviço mantém o núcleo vivo com a tela fechada.
        if (Core.state.value.status.receiving) ReceiveService.start(this)
        lifecycleScope.launch(Dispatchers.IO) { Core.refresh() }
    }

    private fun askFirstPermissions() {
        val want = mutableListOf<String>()
        if (Build.VERSION.SDK_INT >= 33) want += Manifest.permission.POST_NOTIFICATIONS
        if (Build.VERSION.SDK_INT < 29) want += Manifest.permission.WRITE_EXTERNAL_STORAGE
        val missing = want.filter { ContextCompat.checkSelfPermission(this, it) != PackageManager.PERMISSION_GRANTED }
        if (missing.isNotEmpty()) askPermissions.launch(missing.toTypedArray())
    }

    private fun readIntent(i: Intent?) {
        when (i?.action) {
            Intent.ACTION_SEND -> {
                val uri = IntentCompat.getParcelableExtra(i, Intent.EXTRA_STREAM, Uri::class.java)
                share = if (uri != null) Share(listOf(uri), null)
                else Util.sharedText(i.getStringExtra(Intent.EXTRA_TEXT), i.getStringExtra(Intent.EXTRA_SUBJECT))?.let { Share(emptyList(), it) }
            }
            Intent.ACTION_SEND_MULTIPLE -> {
                val uris = IntentCompat.getParcelableArrayListExtra(i, Intent.EXTRA_STREAM, Uri::class.java).orEmpty()
                if (uris.isNotEmpty()) share = Share(uris, null)
            }
        }
        // Já tratado: não repetir ao girar a tela.
        i?.action = Intent.ACTION_MAIN
    }

    fun pickFilesFor(d: Device) {
        pickTarget = d
        pickFiles.launch(arrayOf("*/*"))
    }

    fun pickMediaFor(d: Device) {
        pickTarget = d
        pickMedia.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageAndVideo))
    }

    fun scanQr(prompt: String, then: (String) -> Unit) {
        onScan = then
        scan.launch(
            ScanOptions().setDesiredBarcodeFormats(ScanOptions.QR_CODE).setPrompt(prompt)
                .setBeepEnabled(false).setOrientationLocked(false),
        )
    }

    fun say(msg: String) = Toast.makeText(this, msg, Toast.LENGTH_LONG).show()

    /** Envia (arquivos ou texto) e liga o serviço para o envio seguir com a tela fechada. */
    fun sendTo(d: Device, s: Share) {
        lifecycleScope.launch {
            try {
                withContext(Dispatchers.IO) {
                    if (s.uris.isNotEmpty()) {
                        val batch = Sender.prepare(this@MainActivity, s.uris)
                        try {
                            Sender.started(Core.send(d.fingerprint, batch.paths, null), batch)
                        } catch (e: Exception) {
                            batch.close()
                            throw e
                        }
                    } else if (s.text != null) {
                        Core.send(d.fingerprint, emptyList(), s.text)
                    }
                }
                if (share == s) share = null
                ReceiveService.start(this@MainActivity)
            } catch (e: Exception) {
                say(Errors.call(this@MainActivity, e))
            }
        }
    }

    fun open(uri: Uri, mime: String?) {
        try {
            startActivity(
                Intent(Intent.ACTION_VIEW).setDataAndType(uri, mime ?: contentResolver.getType(uri))
                    .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION),
            )
        } catch (_: Exception) {
            say(getString(R.string.failed))
        }
    }
}
