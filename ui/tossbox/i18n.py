"""Textos da interface: português do Brasil (padrão) e inglês."""

import os

_lang = "pt-BR"

# chave: (português, inglês)
STRINGS = {
    "app.name": ("Tossbox", "Tossbox"),
    "app.tagline": ("Envie arquivos para qualquer aparelho.", "Send files to any device."),
    # janela principal
    "main.this_computer": ("Este computador", "This computer"),
    "main.visible_as": ("Visível como “{name}”", "Visible as “{name}”"),
    "main.searching": ("Procurando aparelhos por perto…", "Looking for nearby devices…"),
    "main.searching_hint": (
        "Abra o Tossbox ou o LocalSend no outro aparelho, na mesma rede Wi-Fi ou cabo.",
        "Open Tossbox or LocalSend on the other device, on the same Wi-Fi or wired network.",
    ),
    "main.drop_hint": ("Solte sobre um aparelho para enviar", "Drop onto a device to send"),
    "main.send": ("Enviar…", "Send…"),
    "main.send_files": ("Arquivos…", "Files…"),
    "main.send_folder": ("Pasta…", "Folder…"),
    "main.send_text": ("Texto ou link…", "Text or link…"),
    "main.refresh": ("Procurar de novo", "Search again"),
    "main.history": ("Histórico", "History"),
    "main.settings": ("Ajustes", "Settings"),
    "main.choose_device": ("Escolha um aparelho primeiro", "Choose a device first"),
    "main.no_devices": ("Nenhum aparelho por perto ainda", "No nearby devices yet"),
    "main.pick_device": ("Enviar para qual aparelho?", "Send to which device?"),
    "main.receiving_from": ("Recebe de: {who}", "Receives from: {who}"),
    "main.folder": ("Pasta: {path}", "Folder: {path}"),
    "main.offline": ("Rede local desligada", "Local network off"),
    "main.daemon_down": ("Reconectando ao núcleo do Tossbox…", "Reconnecting to the Tossbox core…"),
    "main.port_error": ("Não foi possível abrir a rede local: {error}", "Could not open the local network: {error}"),
    "main.scanning": ("Procurando na rede…", "Scanning the network…"),
    # menu do aparelho
    "device.send_files": ("Enviar arquivos…", "Send files…"),
    "device.send_folder": ("Enviar pasta…", "Send folder…"),
    "device.send_text": ("Enviar texto ou link…", "Send text or link…"),
    "device.favorite": ("Favorito", "Favorite"),
    "device.always_accept": ("Sempre aceitar deste aparelho", "Always accept from this device"),
    "device.unverified": ("não verificado", "not verified"),
    "device.type.mobile": ("Celular", "Phone"),
    "device.type.desktop": ("Computador", "Computer"),
    "device.type.web": ("Navegador", "Browser"),
    "device.type.headless": ("Terminal", "Terminal"),
    "device.type.server": ("Servidor", "Server"),
    # transferências
    "tr.sending_to": ("Enviando para {name}", "Sending to {name}"),
    "tr.receiving_from": ("Recebendo de {name}", "Receiving from {name}"),
    "tr.waiting": ("Aguardando {name} aceitar…", "Waiting for {name} to accept…"),
    "tr.asking": ("{name} quer enviar", "{name} wants to send"),
    "tr.progress": ("{done} de {total}", "{done} of {total}"),
    "tr.done_out": ("Enviado para {name}", "Sent to {name}"),
    "tr.done_in": ("Recebido de {name}", "Received from {name}"),
    "tr.text_done": ("Mensagem entregue a {name}", "Message delivered to {name}"),
    "tr.declined": ("{name} recusou", "{name} declined"),
    "tr.declined_in": ("Você recusou o envio de {name}", "You declined {name}'s transfer"),
    "tr.canceled": ("Cancelado", "Canceled"),
    "tr.canceled_by_receiver": ("{name} cancelou", "{name} canceled"),
    "tr.canceled_by_sender": ("{name} desistiu de enviar", "{name} canceled the transfer"),
    "tr.busy": ("{name} está ocupado com outro envio", "{name} is busy with another transfer"),
    "tr.failed": ("Falhou: {error}", "Failed: {error}"),
    "tr.pin": ("{name} pede um PIN", "{name} asks for a PIN"),
    "tr.pin_invalid": ("PIN errado", "Wrong PIN"),
    "tr.too_many": ("Tentativas demais; aguarde alguns minutos", "Too many attempts; wait a few minutes"),
    "tr.cancel": ("Cancelar", "Cancel"),
    "tr.show_in_folder": ("Mostrar na pasta", "Show in folder"),
    "tr.close": ("Fechar", "Close"),
    # pedido recebido
    "req.title": ("Pedido de envio", "Incoming transfer"),
    "req.wants": ("quer enviar {what}", "wants to send {what}"),
    "req.accept": ("Aceitar", "Accept"),
    "req.decline": ("Recusar", "Decline"),
    "req.always": ("Sempre aceitar deste aparelho", "Always accept from this device"),
    "req.unverified": (
        "Este aparelho não apresentou certificado; não dá para confirmar quem ele é.",
        "This device presented no certificate; its identity cannot be confirmed.",
    ),
    "req.saved_to": ("Os arquivos vão para {path}", "Files will be saved to {path}"),
    # mensagem
    "msg.title": ("Mensagem", "Message"),
    "msg.from": ("Mensagem de {name}", "Message from {name}"),
    "msg.sent": ("enviou uma mensagem", "sent a message"),
    "msg.copy": ("Copiar", "Copy"),
    "msg.copied": ("Copiado", "Copied"),
    "msg.open_link": ("Abrir link", "Open link"),
    # enviar texto
    "text.title": ("Enviar texto ou link", "Send text or link"),
    "text.to": ("Para {name}", "To {name}"),
    "text.placeholder": ("Escreva ou cole aqui…", "Type or paste here…"),
    "text.send": ("Enviar", "Send"),
    "text.cancel": ("Cancelar", "Cancel"),
    # pin
    "pin.title": ("PIN", "PIN"),
    "pin.ask": ("{name} pede um PIN para receber.", "{name} asks for a PIN to receive."),
    "pin.wrong": ("PIN errado. Tente de novo.", "Wrong PIN. Try again."),
    "pin.send": ("Enviar", "Send"),
    # histórico
    "hist.title": ("Histórico", "History"),
    "hist.empty": ("Nada enviado ou recebido ainda.", "Nothing sent or received yet."),
    "hist.clear": ("Limpar histórico", "Clear history"),
    "hist.clear_confirm": ("Limpar o histórico? Os arquivos não serão apagados.", "Clear the history? Files are not deleted."),
    "hist.sent": ("Enviado para {name}", "Sent to {name}"),
    "hist.received": ("Recebido de {name}", "Received from {name}"),
    "hist.message_from": ("Mensagem de {name}", "Message from {name}"),
    "hist.message_to": ("Mensagem para {name}", "Message to {name}"),
    "hist.and_more": ("{first} e mais {n}", "{first} and {n} more"),
    "hist.today": ("hoje, {time}", "today, {time}"),
    "hist.yesterday": ("ontem, {time}", "yesterday, {time}"),
    "hist.canceled": ("cancelado", "canceled"),
    "hist.failed": ("falhou", "failed"),
    # ajustes
    "set.title": ("Ajustes", "Settings"),
    "set.device": ("Este aparelho", "This device"),
    "set.name": ("Nome", "Name"),
    "set.name_hint": ("É o nome que os outros aparelhos veem.", "The name other devices see."),
    "set.fingerprint": ("Identidade: {fp}", "Identity: {fp}"),
    "set.receive": ("Recebimento", "Receiving"),
    "set.folder": ("Pasta", "Folder"),
    "set.choose": ("Escolher…", "Choose…"),
    "set.who": ("Quem pode enviar", "Who can send"),
    "set.who.everyone": ("Todos na rede", "Everyone"),
    "set.who.paired": ("Só favoritos", "Favorites only"),
    "set.who.nobody": ("Ninguém", "Nobody"),
    "set.who_hint.paired": (
        "Só os aparelhos que você marcou como favoritos. O pareamento chega na versão 0.2.",
        "Only devices you marked as favorites. Pairing arrives in version 0.2.",
    ),
    "set.auto_accept": ("Aceitar sozinho dos favoritos", "Auto-accept from favorites"),
    "set.pin": ("Pedir PIN", "Require PIN"),
    "set.pin_placeholder": ("PIN", "PIN"),
    "set.favorites": ("Aparelhos favoritos", "Favorite devices"),
    "set.favorites_empty": (
        "Nenhum ainda. Clique em um aparelho na janela principal para marcá-lo.",
        "None yet. Click a device in the main window to mark it.",
    ),
    "set.remove": ("Remover", "Remove"),
    "set.auto": ("aceita sozinho", "auto-accept"),
    "set.appearance": ("Aparência", "Appearance"),
    "set.theme": ("Tema", "Theme"),
    "set.theme.auto": ("Automático", "Automatic"),
    "set.theme.light": ("Claro", "Light"),
    "set.theme.dark": ("Escuro", "Dark"),
    "set.icon": ("Ícone", "Icon"),
    "set.language": ("Idioma", "Language"),
    "set.language_hint": ("Vale ao abrir o Tossbox de novo.", "Applies when Tossbox is reopened."),
    "set.general": ("Geral", "General"),
    "set.autostart": ("Abrir ao entrar na sessão", "Open at login"),
    "set.network": ("Rede local", "Local network"),
    "set.localsend": ("Compatível com o LocalSend", "LocalSend compatible"),
    "set.localsend_hint": (
        "Envia e recebe na mesma rede, também com os apps do LocalSend. Desligado, o Tossbox some da rede local.",
        "Send and receive on the same network, also with LocalSend apps. When off, Tossbox leaves the local network.",
    ),
    "set.port": ("Porta", "Port"),
    "set.server": ("Servidor Tossbox", "Tossbox server"),
    "set.server_on": ("Usar servidor", "Use server"),
    "set.server_address": ("Endereço", "Address"),
    "set.server_hint": (
        "Para enviar quando os aparelhos estão em redes diferentes, por um servidor Tossbox seu.",
        "To send when devices are on different networks, through your own Tossbox server.",
    ),
    "srv.state": ("Situação", "Status"),
    "srv.off": ("Desligado", "Off"),
    "srv.connecting": ("Conectando…", "Connecting…"),
    "srv.disconnected": ("Sem conexão com o servidor", "Not connected to the server"),
    "srv.connected_member": ("Conectado", "Connected"),
    "srv.connected_guest": (
        "Conectado, mas este aparelho ainda não entrou: use um convite ou um código de pareamento",
        "Connected, but this device has not joined yet: use an invite or a pairing code",
    ),
    "srv.invite": ("Convite", "Invite"),
    "srv.invite_hint": (
        "Só na primeira vez. Quem cuida do servidor gera com: sudo tossbox-server invite",
        "First time only. The server's owner creates one with: sudo tossbox-server invite",
    ),
    "srv.join": ("Entrar", "Join"),
    "srv.joining": ("Conectando ao servidor…", "Connecting to the server…"),
    "srv.need_address": ("Informe o endereço do servidor", "Enter the server address"),
    "srv.pair": ("Parear aparelho", "Pair a device"),
    "srv.pair_hint": (
        "Um aparelho mostra o código, o outro digita. Depois eles se acham em qualquer rede.",
        "One device shows the code, the other enters it. Then they find each other on any network.",
    ),
    "srv.show_code": ("Mostrar código…", "Show code…"),
    "srv.enter_code": ("Digitar código…", "Enter code…"),
    "srv.paired": ("Aparelhos pareados", "Paired devices"),
    "srv.paired_empty": ("Nenhum aparelho pareado pelo servidor.", "No devices paired through the server."),
    "srv.online": ("conectado ao servidor", "connected to the server"),
    "srv.offline": ("desconectado", "offline"),
    "pair.title": ("Parear aparelho", "Pair a device"),
    "pair.show_heading": ("Código de pareamento", "Pairing code"),
    "pair.show_hint": (
        "No outro aparelho, digite este código no Tossbox ou aponte a câmera para o QR.",
        "On the other device, enter this code in Tossbox or point the camera at the QR code.",
    ),
    "pair.asking": ("Falando com o servidor…", "Talking to the server…"),
    "pair.expires_in": ("Vale por mais {min}:{sec}", "Valid for {min}:{sec} more"),
    "pair.expired": ("O código venceu.", "The code expired."),
    "pair.new_code": ("Novo código", "New code"),
    "pair.done": ("Pareado com {name}.", "Paired with {name}."),
    "pair.enter_heading": ("Digite o código", "Enter the code"),
    "pair.enter_hint": (
        "O código de 6 números que aparece no outro aparelho.",
        "The 6-digit code shown on the other device.",
    ),
    "pair.connect": ("Parear", "Pair"),
    "pair.six_digits": ("O código tem 6 números.", "The code has 6 digits."),
    "pair.err.bad_code": ("Código errado ou vencido.", "Wrong or expired code."),
    "pair.err.too_many": ("Muitas tentativas. Espere alguns minutos.", "Too many attempts. Wait a few minutes."),
    "pair.err.not_member": (
        "Este aparelho ainda não entrou no servidor: use um convite primeiro.",
        "This device has not joined the server yet: use an invite first.",
    ),
    "pair.err.offline": ("O outro aparelho não está conectado.", "The other device is not connected."),
    "tray.paired": ("Pareado com {name}", "Paired with {name}"),
    "set.saved": ("Salvo", "Saved"),
    "set.error": ("Não foi possível salvar: {error}", "Could not save: {error}"),
    "icon.auto": ("Automático", "Automatic"),
    "icon.azul": ("Azul", "Blue"),
    "icon.laranja": ("Laranja", "Orange"),
    "icon.verde": ("Verde", "Green"),
    "icon.roxo": ("Roxo", "Purple"),
    "icon.rosa": ("Rosa", "Pink"),
    "icon.grafite": ("Grafite", "Graphite"),
    "icon.claro": ("Claro", "Light"),
    "icon.mono": ("Monocromático", "Monochrome"),
    # bandeja
    "tray.open": ("Abrir o Tossbox", "Open Tossbox"),
    "tray.send": ("Enviar arquivos…", "Send files…"),
    "tray.quit": ("Sair", "Quit"),
    "tray.request": ("{name} quer enviar {what}", "{name} wants to send {what}"),
    "tray.received": ("Recebido de {name}: {what}", "Received from {name}: {what}"),
    "tray.message": ("Mensagem de {name}", "Message from {name}"),
    "tray.sent": ("Enviado para {name}", "Sent to {name}"),
    "tray.declined": ("{name} recusou o envio", "{name} declined"),
    "tray.failed": ("O envio para {name} não deu certo", "Sending to {name} failed"),
    "tray.receiving": ("Receber arquivos", "Receive files"),
    "tray.about": ("Sobre o Tossbox", "About Tossbox"),
    # escolher aparelho (tossbox --send)
    "pick.title": ("Enviar com o Tossbox", "Send with Tossbox"),
    "pick.heading": ("Enviar para…", "Send to…"),
    "pick.folder": ("{name} (pasta)", "{name} (folder)"),
    "pick.and_more": ("{first} e mais {n}", "{first} and {n} more"),
    "route.via_server": ("pelo servidor", "via server"),
    "route.lan": ("pela rede local", "over the local network"),
    "route.direct": ("pelo servidor, direto", "via server, direct"),
    "route.relay": ("pelo servidor, retransmitido", "via server, relayed"),
    # sobre
    "about.title": ("Sobre o Tossbox", "About Tossbox"),
    "about.version": ("Versão {version}", "Version {version}"),
    "about.credits": (
        "Compatível com o LocalSend (protocolo v2). Feito com Go, Pion WebRTC e PyQt5.",
        "Compatible with LocalSend (protocol v2). Built with Go, Pion WebRTC and PyQt5.",
    ),
    "about.license": (
        "Software livre sob a Licença Apache 2.0. © 2026 Os autores do Tossbox.",
        "Free software under the Apache License 2.0. © 2026 The Tossbox authors.",
    ),
    "about.site": ("Página do projeto", "Project page"),
    "about.license_button": ("Licença", "License"),
    # tamanhos e contagens
    "count.files": ("{n} arquivos", "{n} files"),
    "count.items": ("{n} itens", "{n} items"),
    "count.file": ("1 arquivo", "1 file"),
    "count.devices": ("{n} aparelhos", "{n} devices"),
    "count.device": ("1 aparelho", "1 device"),
    "error.daemon": (
        "Não foi possível iniciar o núcleo do Tossbox (tossboxd).",
        "Could not start the Tossbox core (tossboxd).",
    ),
}


def set_language(lang):
    """Define o idioma: "pt-BR" (padrão) ou "en"."""
    global _lang
    env = os.environ.get("TOSSBOX_LANG")
    if env:
        lang = env
    _lang = "en" if (lang or "").lower().startswith("en") else "pt-BR"


def language():
    return _lang


def tr(key, **kw):
    pair = STRINGS.get(key)
    if pair is None:
        text = key
    else:
        text = pair[1] if _lang == "en" else pair[0]
    if kw:
        try:
            text = text.format(**kw)
        except (KeyError, IndexError):
            pass
    return text
