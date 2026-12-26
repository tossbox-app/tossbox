package io.github.tossbox_app.tossbox

import android.content.ClipData
import android.content.ClipboardManager
import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private enum class Screen { Main, Settings, History }

/** Roda fn fora da thread principal; erros viram um aviso. */
@Composable
private fun rememberRunner(act: MainActivity): (suspend () -> Unit) -> Unit {
    val scope = rememberCoroutineScope()
    return { fn ->
        scope.launch {
            try {
                withContext(Dispatchers.IO) { fn() }
            } catch (e: Exception) {
                act.say(Errors.call(act, e))
            }
        }
    }
}

@Composable
fun App(act: MainActivity) {
    val s by Core.state.collectAsState()
    var screen by rememberSaveable { mutableStateOf(Screen.Main) }
    LaunchedEffect(s.started, s.status.receiving) {
        if (s.started && s.status.receiving) ReceiveService.start(act)
    }
    when (screen) {
        Screen.Main -> MainScreen(act, s, onSettings = { screen = Screen.Settings }, onHistory = { screen = Screen.History })
        Screen.Settings -> {
            BackHandler { screen = Screen.Main }
            SettingsScreen(act, s, onBack = { screen = Screen.Main })
        }
        Screen.History -> {
            BackHandler { screen = Screen.Main }
            HistoryScreen(act, s, onBack = { screen = Screen.Main })
        }
    }
    Dialogs(act, s)
}

// ---------------------------------------------------------------- principal

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun MainScreen(act: MainActivity, s: UiState, onSettings: () -> Unit, onHistory: () -> Unit) {
    val ctx = LocalContext.current
    val run = rememberRunner(act)
    var sheetFor by remember { mutableStateOf<Device?>(null) }
    var askAddress by remember { mutableStateOf(false) }
    var textFor by remember { mutableStateOf<Device?>(null) }
    Scaffold(
        topBar = {
            TopAppBar(
                title = {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Image(painterResource(R.drawable.ic_logo), null, Modifier.size(32.dp))
                        Spacer(Modifier.width(10.dp))
                        Text("Tossbox", fontWeight = FontWeight.SemiBold)
                    }
                },
                actions = {
                    IconButton(onClick = onHistory) { Icon(Icons.AutoMirrored.Filled.List, stringResource(R.string.history)) }
                    IconButton(onClick = onSettings) { Icon(Icons.Filled.Settings, stringResource(R.string.settings)) }
                },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.background),
            )
        },
    ) { pad ->
        LazyColumn(
            Modifier.fillMaxSize().padding(pad),
            contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 24.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            item { ReceiveCard(s) { on -> run { Core.setReceiving(on) } } }
            if (s.startError.isNotEmpty() || s.status.error.isNotEmpty()) {
                item {
                    Text(
                        Errors.start(ctx, s.status.error.ifEmpty { s.startError }),
                        color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall,
                    )
                }
            } else if (s.status.preferredPort > 0 && s.status.port > 0) {
                item {
                    Text(
                        stringResource(R.string.port_fallback, s.status.preferredPort, s.status.port),
                        color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodySmall,
                    )
                }
            }
            act.share?.let { sh -> item { ShareBanner(sh) { act.share = null } } }
            item {
                Row(Modifier.fillMaxWidth().padding(top = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text(stringResource(R.string.nearby), style = MaterialTheme.typography.titleMedium, modifier = Modifier.weight(1f))
                    if (s.scanning) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                    IconButton(onClick = { run { Core.refresh() } }) { Icon(Icons.Filled.Refresh, stringResource(R.string.refresh)) }
                    IconButton(onClick = { askAddress = true }) { Icon(Icons.Filled.Add, stringResource(R.string.add_by_address)) }
                }
            }
            if (s.devices.isEmpty()) {
                item { EmptyDevices() }
            }
            items(s.devices, key = { it.fingerprint }) { d ->
                DeviceRow(d) {
                    val sh = act.share
                    if (sh != null) act.sendTo(d, sh) else sheetFor = d
                }
            }
            val ts = s.transfers.values.reversed().take(12)
            if (ts.isNotEmpty()) {
                item { Text(stringResource(R.string.transfers), style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(top = 8.dp)) }
                items(ts, key = { "t" + it.id }) { t -> TransferRow(t) { run { Core.cancel(t.id) } } }
            }
        }
    }
    sheetFor?.let { d ->
        ModalBottomSheet(onDismissRequest = { sheetFor = null }) {
            DeviceSheet(
                d,
                onMedia = { sheetFor = null; act.pickMediaFor(d) },
                onFiles = { sheetFor = null; act.pickFilesFor(d) },
                onText = { sheetFor = null; textFor = d },
                onFavorite = { fav, auto -> run { Core.setFavorite(d.fingerprint, fav, auto) }; sheetFor = d.copy(favorite = fav, autoAccept = auto) },
            )
        }
    }
    textFor?.let { d ->
        TextDialog(stringResource(R.string.send_to, d.alias), stringResource(R.string.text_hint), stringResource(R.string.send), onDismiss = { textFor = null }) { txt ->
            textFor = null
            if (txt.isNotBlank()) act.sendTo(d, Share(emptyList(), txt))
        }
    }
    if (askAddress) {
        val notFound = stringResource(R.string.not_found)
        TextDialog(stringResource(R.string.add_by_address), stringResource(R.string.address_hint), stringResource(R.string.ok), keyboard = KeyboardType.Uri, onDismiss = { askAddress = false }) { addr ->
            askAddress = false
            if (addr.isNotBlank()) run {
                try {
                    Core.probe(addr.trim())
                } catch (_: Exception) {
                    throw Exception(notFound)
                }
            }
        }
    }
}

@Composable
private fun ReceiveCard(s: UiState, onToggle: (Boolean) -> Unit) {
    Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer), shape = RoundedCornerShape(18.dp)) {
        Row(Modifier.padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(stringResource(R.string.receive_files), style = MaterialTheme.typography.titleMedium)
                val sub = when {
                    !s.started -> "…"
                    !s.status.receiving -> stringResource(R.string.receive_off)
                    s.settings.whoCanSend == "paired" -> stringResource(R.string.receive_on, s.status.name) + " · " + stringResource(R.string.receive_only_favorites)
                    else -> stringResource(R.string.receive_on, s.status.name) + (s.status.addresses.firstOrNull()?.let { " · $it" } ?: "")
                }
                Text(sub, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Switch(checked = s.status.receiving, onCheckedChange = onToggle, enabled = s.started)
        }
    }
}

@Composable
private fun ShareBanner(sh: Share, onCancel: () -> Unit) {
    Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer), shape = RoundedCornerShape(18.dp)) {
        Row(Modifier.padding(start = 16.dp, top = 8.dp, bottom = 8.dp), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(stringResource(R.string.choose_device), style = MaterialTheme.typography.titleSmall)
                Text(
                    if (sh.uris.isNotEmpty()) stringResource(R.string.sharing_n, sh.count) else sh.text.orEmpty(),
                    style = MaterialTheme.typography.bodySmall, maxLines = 2, overflow = TextOverflow.Ellipsis,
                )
            }
            IconButton(onClick = onCancel) { Icon(Icons.Filled.Close, stringResource(R.string.cancel)) }
        }
    }
}

@Composable
private fun EmptyDevices() {
    Column(Modifier.fillMaxWidth().padding(vertical = 24.dp), horizontalAlignment = Alignment.CenterHorizontally) {
        CircularProgressIndicator(Modifier.size(28.dp), strokeWidth = 3.dp)
        Spacer(Modifier.height(12.dp))
        Text(stringResource(R.string.no_devices), style = MaterialTheme.typography.bodyMedium)
        Spacer(Modifier.height(6.dp))
        Text(
            stringResource(R.string.no_devices_hint), style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(horizontal = 12.dp),
        )
    }
}

@Composable
private fun Avatar(name: String, type: String) {
    val c = when (type) {
        "mobile" -> Brand.Top
        "web" -> Color(0xFF8E6CF0)
        else -> Brand.Base
    }
    Box(Modifier.size(42.dp).clip(CircleShape).background(c), contentAlignment = Alignment.Center) {
        Text(name.trim().take(1).uppercase().ifEmpty { "?" }, color = Color.White, fontWeight = FontWeight.Bold)
    }
}

@Composable
private fun DeviceRow(d: Device, onClick: () -> Unit) {
    Card(
        Modifier.fillMaxWidth().clickable(onClick = onClick),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer), shape = RoundedCornerShape(16.dp),
    ) {
        Row(Modifier.padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
            Avatar(d.alias, d.type)
            Spacer(Modifier.width(12.dp))
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(d.alias, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false))
                    if (d.favorite) {
                        Spacer(Modifier.width(4.dp))
                        Icon(Icons.Filled.Star, stringResource(R.string.favorite), Modifier.size(16.dp), tint = Color(0xFFF5B400))
                    }
                }
                val route = if (d.viaServer) stringResource(R.string.route_server) else stringResource(R.string.route_lan)
                val extra = listOfNotNull(d.model.ifEmpty { null }, route, if (d.paired) stringResource(R.string.paired) else null)
                Text(extra.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1)
            }
        }
    }
}

@Composable
private fun DeviceSheet(d: Device, onMedia: () -> Unit, onFiles: () -> Unit, onText: () -> Unit, onFavorite: (Boolean, Boolean) -> Unit) {
    Column(Modifier.padding(horizontal = 20.dp).padding(bottom = 28.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Avatar(d.alias, d.type)
            Spacer(Modifier.width(12.dp))
            Column {
                Text(stringResource(R.string.send_to, d.alias), style = MaterialTheme.typography.titleMedium)
                Text(listOf(d.model, d.ip).filter { it.isNotEmpty() }.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        Spacer(Modifier.height(16.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = onMedia, Modifier.weight(1f)) { Text(stringResource(R.string.send_media), maxLines = 1) }
            Button(onClick = onFiles, Modifier.weight(1f)) { Text(stringResource(R.string.send_files), maxLines = 1) }
        }
        OutlinedButton(onClick = onText, Modifier.fillMaxWidth()) { Text(stringResource(R.string.send_text)) }
        Spacer(Modifier.height(8.dp))
        SwitchRow(stringResource(R.string.favorite), d.favorite) { onFavorite(it, d.autoAccept && it) }
        SwitchRow(stringResource(R.string.always_accept), d.autoAccept) { onFavorite(d.favorite || it, it) }
    }
}

@Composable
private fun SwitchRow(label: String, checked: Boolean, enabled: Boolean = true, onChange: (Boolean) -> Unit) {
    Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(label, Modifier.weight(1f), style = MaterialTheme.typography.bodyLarge)
        Switch(checked = checked, onCheckedChange = onChange, enabled = enabled)
    }
}

@Composable
private fun pathLabel(p: String) = when (p) {
    "lan" -> stringResource(R.string.path_lan)
    "direct" -> stringResource(R.string.path_direct)
    "relay" -> stringResource(R.string.path_relay)
    else -> ""
}

@Composable
private fun TransferRow(t: Transfer, onCancel: () -> Unit) {
    val ctx = LocalContext.current
    Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer), shape = RoundedCornerShape(16.dp)) {
        Column(Modifier.padding(12.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    val title = when {
                        t.state == "running" && t.incoming -> stringResource(R.string.receiving_from, t.peer.alias)
                        t.state == "running" -> stringResource(R.string.sending_to, t.peer.alias)
                        t.state == "done" && t.incoming -> stringResource(R.string.received_from, t.peer.alias)
                        t.state == "done" -> stringResource(R.string.sent_to, t.peer.alias)
                        t.state == "waiting" -> stringResource(R.string.sending_to, t.peer.alias)
                        t.state == "asking" -> stringResource(R.string.request_title, t.peer.alias)
                        t.state == "declined" -> stringResource(R.string.declined_by, t.peer.alias)
                        t.state == "canceled" -> stringResource(R.string.canceled)
                        t.state == "pin_required" -> stringResource(R.string.pin_needed_title)
                        t.state == "busy" -> stringResource(R.string.busy, t.peer.alias)
                        else -> stringResource(R.string.failed)
                    }
                    Text(title, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    val detail = when {
                        t.state == "waiting" -> stringResource(R.string.waiting)
                        t.state == "done" && t.incoming -> stringResource(R.string.saved_in)
                        t.state == "running" -> "${t.current} · ${Util.size(t.bytes)} / ${Util.size(t.total)}"
                        else -> Errors.transfer(ctx, t.error)
                    }
                    val path = pathLabel(t.path)
                    Text(
                        listOf(detail, path).filter { it.isNotEmpty() }.joinToString(" · "),
                        style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 2, overflow = TextOverflow.Ellipsis,
                    )
                }
                if (!t.finished) IconButton(onClick = onCancel) { Icon(Icons.Filled.Close, stringResource(R.string.cancel)) }
            }
            if (t.state == "running") {
                Spacer(Modifier.height(6.dp))
                LinearProgressIndicator(progress = { t.fraction }, modifier = Modifier.fillMaxWidth())
            }
        }
    }
}

// ---------------------------------------------------------------- diálogos

@Composable
private fun TextDialog(
    title: String,
    hint: String,
    okLabel: String,
    initial: String = "",
    keyboard: KeyboardType = KeyboardType.Text,
    onDismiss: () -> Unit,
    onOk: (String) -> Unit,
) {
    var v by remember { mutableStateOf(initial) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = {
            OutlinedTextField(
                v, { v = it }, label = { Text(hint) }, singleLine = keyboard != KeyboardType.Text,
                keyboardOptions = KeyboardOptions(keyboardType = keyboard), modifier = Modifier.fillMaxWidth(),
            )
        },
        confirmButton = { TextButton(onClick = { onOk(v) }) { Text(okLabel) } },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.cancel)) } },
    )
}

@Composable
private fun Dialogs(act: MainActivity, s: UiState) {
    val run = rememberRunner(act)
    // Pedido de envio para este aparelho.
    s.requests.firstOrNull()?.let { r ->
        var always by remember(r.id) { mutableStateOf(false) }
        AlertDialog(
            onDismissRequest = {},
            title = { Text(stringResource(R.string.request_title, r.peer.alias)) },
            text = {
                Column {
                    val shown = r.files.take(6)
                    shown.forEach { f -> Text("• ${f.name}  (${Util.size(f.size)})", style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis) }
                    if (r.files.size > shown.size) Text("… +${r.files.size - shown.size}", style = MaterialTheme.typography.bodySmall)
                    if (r.files.size > 1) {
                        Spacer(Modifier.height(6.dp))
                        Text(stringResource(R.string.n_files, r.files.size) + " · " + Util.size(r.total), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.clickable { always = !always }) {
                        Checkbox(always, { always = it })
                        Text(stringResource(R.string.request_always), style = MaterialTheme.typography.bodyMedium)
                    }
                }
            },
            confirmButton = { TextButton(onClick = { run { Core.decide(r.id, true, always) } }) { Text(stringResource(R.string.accept)) } },
            dismissButton = { TextButton(onClick = { run { Core.decide(r.id, false) } }) { Text(stringResource(R.string.decline)) } },
        )
        return
    }
    // Mensagem de texto recebida.
    s.messages.firstOrNull()?.let { m ->
        val copied = stringResource(R.string.copied)
        AlertDialog(
            onDismissRequest = { Core.dismissMessage(m.id) },
            title = { Text(stringResource(R.string.message_from, m.peer.alias)) },
            text = { Text(m.text, Modifier.verticalScroll(rememberScrollState())) },
            confirmButton = {
                Row {
                    if (Util.isLink(m.text)) TextButton(onClick = { Core.dismissMessage(m.id); act.open(Uri.parse(m.text.trim()), null) }) { Text(stringResource(R.string.open)) }
                    TextButton(onClick = {
                        act.getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("Tossbox", m.text))
                        act.say(copied)
                        Core.dismissMessage(m.id)
                    }) { Text(stringResource(R.string.copy)) }
                }
            },
            dismissButton = { TextButton(onClick = { Core.dismissMessage(m.id) }) { Text(stringResource(R.string.close)) } },
        )
        return
    }
    // Um envio parou pedindo PIN.
    val handled = remember { mutableStateListOf<String>() }
    s.transfers.values.firstOrNull { !it.incoming && it.state == "pin_required" && it.id !in handled }?.let { t ->
        val title = if (t.error == "pin_invalid") stringResource(R.string.pin_wrong) else stringResource(R.string.pin_needed)
        TextDialog(title, stringResource(R.string.pin_hint), stringResource(R.string.send), keyboard = KeyboardType.NumberPassword, onDismiss = {
            handled += t.id
            Sender.drop(t.id)
        }) { pin ->
            handled += t.id
            run { Sender.moved(t.id, Core.retryWithPin(t.id, pin)) }
        }
    }
}

// ---------------------------------------------------------------- ajustes

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun Page(title: String, onBack: () -> Unit, actions: @Composable () -> Unit = {}, content: @Composable () -> Unit) {
    Scaffold(
        topBar = {
            TopAppBar(
                title = { Text(title) },
                navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.back)) } },
                actions = { actions() },
                colors = TopAppBarDefaults.topAppBarColors(containerColor = MaterialTheme.colorScheme.background),
            )
        },
    ) { pad ->
        Column(Modifier.fillMaxSize().padding(pad).verticalScroll(rememberScrollState()).padding(16.dp, 4.dp, 16.dp, 32.dp)) { content() }
    }
}

@Composable
private fun Section(title: String, content: @Composable () -> Unit) {
    Text(title, style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.primary, modifier = Modifier.padding(top = 18.dp, bottom = 6.dp))
    Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer), shape = RoundedCornerShape(18.dp)) {
        Column(Modifier.fillMaxWidth().padding(16.dp)) { content() }
    }
}

@Composable
private fun SettingsScreen(act: MainActivity, s: UiState, onBack: () -> Unit) {
    val run = rememberRunner(act)
    var edit by remember(s.settings) { mutableStateOf(s.settings) }
    var showCode by remember { mutableStateOf(false) }
    var typeCode by remember { mutableStateOf(false) }
    val savedMsg = stringResource(R.string.s_saved)
    val scanPrompt = stringResource(R.string.s_scan_prompt)
    fun pairedMsg(p: PairedPeer) = act.getString(R.string.pair_done, p.name)

    Page(stringResource(R.string.settings), onBack) {
        Section(stringResource(R.string.s_device)) {
            OutlinedTextField(edit.name, { edit = edit.copy(name = it.take(64)) }, label = { Text(stringResource(R.string.s_name)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
        }
        Section(stringResource(R.string.s_receive)) {
            Text(stringResource(R.string.s_who), style = MaterialTheme.typography.bodyMedium)
            listOf("everyone" to R.string.s_who_everyone, "paired" to R.string.s_who_paired, "nobody" to R.string.s_who_nobody).forEach { (v, res) ->
                Row(
                    Modifier.fillMaxWidth().selectable(edit.whoCanSend == v, onClick = { edit = edit.copy(whoCanSend = v) }),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    RadioButton(edit.whoCanSend == v, { edit = edit.copy(whoCanSend = v) })
                    Text(stringResource(res))
                }
            }
            SwitchRow(stringResource(R.string.s_auto), edit.autoAccept) { edit = edit.copy(autoAccept = it) }
            OutlinedTextField(
                edit.pin, { edit = edit.copy(pin = it.take(32)) }, label = { Text(stringResource(R.string.s_pin)) }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.NumberPassword), modifier = Modifier.fillMaxWidth(),
            )
            SwitchRow(stringResource(R.string.s_localsend), edit.localSend) { edit = edit.copy(localSend = it) }
            Text(stringResource(R.string.s_folder), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Button(
            onClick = { run { Core.saveSettings(edit); withContext(Dispatchers.Main) { act.say(savedMsg) } } },
            enabled = edit != s.settings && edit.name.isNotBlank(),
            modifier = Modifier.fillMaxWidth().padding(top = 12.dp),
        ) { Text(stringResource(R.string.s_save)) }

        ServerSection(act, s, run, scanPrompt, onShowCode = { showCode = true }, onTypeCode = { typeCode = true }, pairedMsg = ::pairedMsg)

        Section(stringResource(R.string.s_about)) {
            Text(stringResource(R.string.s_version, BuildConfig.VERSION_NAME, Core.coreVersion), style = MaterialTheme.typography.bodyMedium)
            Text(stringResource(R.string.s_license), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Text("github.com/tossbox-app/tossbox", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.primary)
        }
    }
    if (typeCode) {
        TextDialog(stringResource(R.string.s_type_code), stringResource(R.string.code_hint), stringResource(R.string.ok), keyboard = KeyboardType.Number, onDismiss = { typeCode = false }) { code ->
            typeCode = false
            run {
                val p = Core.pairClaim(Util.pairDigits(code))
                withContext(Dispatchers.Main) { act.say(pairedMsg(p)) }
            }
        }
    }
    if (showCode) ShowCodeDialog(act) { showCode = false }
}

@Composable
private fun ServerSection(
    act: MainActivity,
    s: UiState,
    run: (suspend () -> Unit) -> Unit,
    scanPrompt: String,
    onShowCode: () -> Unit,
    onTypeCode: () -> Unit,
    pairedMsg: (PairedPeer) -> String,
) {
    val sv = s.server
    var address by remember(sv.address) { mutableStateOf(sv.address) }
    var invite by remember { mutableStateOf("") }
    Section(stringResource(R.string.s_server)) {
        Text(stringResource(R.string.s_server_about), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.height(8.dp))
        val state = when {
            !sv.enabled -> stringResource(R.string.s_state_off)
            sv.connected && !sv.member -> stringResource(R.string.s_state_member_no)
            sv.connected -> stringResource(R.string.s_state_connected)
            sv.state.startsWith("disconnected") -> sv.error.ifEmpty { sv.state }
            else -> stringResource(R.string.s_state_connecting)
        }
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.size(10.dp).clip(CircleShape).background(if (sv.connected) Brand.Ok else if (sv.enabled) Color(0xFFF5B400) else Color.Gray))
            Spacer(Modifier.width(8.dp))
            Text(state, style = MaterialTheme.typography.bodyMedium)
        }
        Spacer(Modifier.height(8.dp))
        Button(onClick = {
            act.scanQr(scanPrompt) { link ->
                run {
                    val p = Core.pairLink(link)
                    withContext(Dispatchers.Main) { act.say(pairedMsg(p)) }
                }
            }
        }, modifier = Modifier.fillMaxWidth()) { Text(stringResource(R.string.s_scan_qr)) }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedButton(onClick = onTypeCode, enabled = sv.connected, modifier = Modifier.weight(1f)) { Text(stringResource(R.string.s_type_code), maxLines = 1) }
            OutlinedButton(onClick = onShowCode, enabled = sv.connected && sv.member, modifier = Modifier.weight(1f)) { Text(stringResource(R.string.s_show_code), maxLines = 1) }
        }
        Spacer(Modifier.height(8.dp))
        OutlinedTextField(address, { address = it.trim() }, label = { Text(stringResource(R.string.s_server_address)) }, placeholder = { Text("https://share.example.com") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri), modifier = Modifier.fillMaxWidth())
        OutlinedTextField(invite, { invite = it.trim() }, label = { Text(stringResource(R.string.s_server_invite)) }, singleLine = true, modifier = Modifier.fillMaxWidth())
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.padding(top = 8.dp)) {
            Button(onClick = { run { Core.joinServer(address, invite) } }, enabled = address.isNotBlank(), modifier = Modifier.weight(1f)) { Text(stringResource(R.string.s_server_connect)) }
            if (sv.enabled) OutlinedButton(onClick = { run { Core.leaveServer() } }, modifier = Modifier.weight(1f)) { Text(stringResource(R.string.s_server_disconnect)) }
        }
        if (sv.paired.isNotEmpty()) {
            Spacer(Modifier.height(12.dp))
            Text(stringResource(R.string.s_paired_devices), style = MaterialTheme.typography.titleSmall)
            sv.paired.forEach { p ->
                HorizontalDivider(Modifier.padding(vertical = 6.dp))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(Modifier.size(8.dp).clip(CircleShape).background(if (p.online) Brand.Ok else Color.Gray))
                    Spacer(Modifier.width(8.dp))
                    Text(p.name, Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                    TextButton(onClick = { run { Core.unpair(p.id) } }) { Text(stringResource(R.string.s_unpair)) }
                }
            }
        }
    }
}

@Composable
private fun ShowCodeDialog(act: MainActivity, onDismiss: () -> Unit) {
    var pc by remember { mutableStateOf<PairCode?>(null) }
    var err by remember { mutableStateOf("") }
    var left by remember { mutableStateOf(0L) }
    LaunchedEffect(Unit) {
        try {
            pc = withContext(Dispatchers.IO) { Core.pairCreate() }
        } catch (e: Exception) {
            err = Errors.call(act, e)
        }
    }
    LaunchedEffect(pc) {
        val p = pc ?: return@LaunchedEffect
        while (true) {
            left = p.expires - System.currentTimeMillis() / 1000
            if (left <= 0) break
            delay(1000)
        }
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.s_show_code)) },
        text = {
            Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.fillMaxWidth()) {
                val p = pc
                when {
                    err.isNotEmpty() -> Text(err, color = MaterialTheme.colorScheme.error)
                    p == null -> CircularProgressIndicator()
                    else -> {
                        Box(Modifier.fillMaxWidth(0.85f).aspectRatio(1f).background(Color.White, RoundedCornerShape(12.dp)).padding(12.dp)) { Qr(p.qr) }
                        Spacer(Modifier.height(10.dp))
                        Text("${p.code.take(3)} ${p.code.drop(3)}", style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
                        Text(
                            if (left > 0) "%d:%02d".format(left / 60, left % 60) else "—",
                            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Spacer(Modifier.height(6.dp))
                        Text(stringResource(R.string.pair_show_info), style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.close)) } },
    )
}

/** QR desenhado a partir das linhas de "1" e "0" do núcleo. */
@Composable
private fun Qr(rows: List<String>) {
    Canvas(Modifier.fillMaxSize()) {
        val n = rows.size
        if (n == 0) return@Canvas
        val cell = size.minDimension / n
        rows.forEachIndexed { y, row ->
            row.forEachIndexed { x, ch ->
                if (ch == '1') drawRect(Color.Black, Offset(x * cell, y * cell), Size(cell + 0.5f, cell + 0.5f))
            }
        }
    }
}

// ---------------------------------------------------------------- histórico

@Composable
private fun HistoryScreen(act: MainActivity, s: UiState, onBack: () -> Unit) {
    val run = rememberRunner(act)
    Page(stringResource(R.string.history), onBack, actions = {
        if (s.history.isNotEmpty()) TextButton(onClick = { run { Core.clearHistory() } }) { Text(stringResource(R.string.clear_history)) }
    }) {
        if (s.history.isEmpty()) {
            Text(stringResource(R.string.history_empty), Modifier.padding(top = 24.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        s.history.forEach { h ->
            Card(Modifier.fillMaxWidth().padding(vertical = 4.dp), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer), shape = RoundedCornerShape(16.dp)) {
                Column(Modifier.padding(12.dp)) {
                    val title = if (h.direction == "in") stringResource(R.string.received_from, h.peer.alias) else stringResource(R.string.sent_to, h.peer.alias)
                    Text(title, style = MaterialTheme.typography.titleSmall)
                    Text(h.time.take(16).replace('T', ' '), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (h.text.isNotEmpty() && h.files.isEmpty()) Text(h.text, style = MaterialTheme.typography.bodyMedium, maxLines = 3, overflow = TextOverflow.Ellipsis)
                    h.files.take(8).forEach { f ->
                        val uri = if (h.direction == "in") Saver.uriFor(act, f.path) else null
                        Text(
                            "• ${f.name}" + if (f.size > 0) "  (${Util.size(f.size)})" else "",
                            style = MaterialTheme.typography.bodyMedium,
                            color = if (uri != null) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
                            maxLines = 1, overflow = TextOverflow.Ellipsis,
                            modifier = if (uri != null) Modifier.clickable { act.open(uri, null) } else Modifier,
                        )
                    }
                    if (h.files.size > 8) Text("… +${h.files.size - 8}", style = MaterialTheme.typography.bodySmall)
                }
            }
        }
    }
}
