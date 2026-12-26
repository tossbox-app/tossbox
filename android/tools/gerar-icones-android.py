#!/usr/bin/env python3
"""Gera os ícones do app Android (vetores) a partir do desenho de brand/fonte/gerar-icones.py.

Saída em android/app/src/main/res/drawable: fundo e frente do ícone adaptativo, a camada
monocromática (ícones temáticos do Android 13+), o ícone pequeno das notificações e o logo.
O VectorDrawable não tem stroke-dasharray: o arco tracejado vira uma fileira de pontos.
"""
import importlib.util
import math
import os

AQUI = os.path.dirname(os.path.abspath(__file__))
RAIZ = os.path.normpath(os.path.join(AQUI, '..', '..'))
RES = os.path.join(RAIZ, 'android', 'app', 'src', 'main', 'res', 'drawable')

spec = importlib.util.spec_from_file_location('marca', os.path.join(RAIZ, 'brand', 'fonte', 'gerar-icones.py'))
marca = importlib.util.module_from_spec(spec)
spec.loader.exec_module(marca)
TOPO, BASE, CAIXA, ABA, CARTAO, DETALHE, ARCO = marca.TEMAS['azul']

NS = 'xmlns:android="http://schemas.android.com/apk/res/android"'
NS_AAPT = 'xmlns:aapt="http://schemas.android.com/aapt"'


def pontos_do_arco(passo=48.0):
    """Centros dos pontos ao longo de M432 548 C420 400 500 300 600 268 (traço 2, vão 46)."""
    p = [(432, 548), (420, 400), (500, 300), (600, 268)]

    def b(t):
        u = 1 - t
        return tuple(u**3 * p[0][i] + 3 * u * u * t * p[1][i] + 3 * u * t * t * p[2][i] + t**3 * p[3][i] for i in (0, 1))
    amostras = [b(i / 2000) for i in range(2001)]
    out, acum, prox = [amostras[0]], 0.0, passo
    for a, c in zip(amostras, amostras[1:]):
        acum += math.dist(a, c)
        if acum >= prox:
            out.append(c)
            prox += passo
    return out


def circulos(r):
    return ' '.join(f'M{x - r:.1f},{y:.1f} a{r},{r} 0 1,0 {2 * r},0 a{r},{r} 0 1,0 {-2 * r},0 Z' for x, y in pontos_do_arco())


def alpha(op):
    return f' android:fillAlpha="{op}"'


def desenho(caixa, aba, cartao, detalhe, arco, mono=False):
    a = (lambda op: alpha(op)) if not mono else (lambda op: '')
    aba_op = alpha('0.6') if mono else ''
    linhas = [
        f'<path android:fillColor="{aba}"{aba_op} android:pathData="M300 590 L214 494 H438 L506 590 Z"/>',
        f'<path android:fillColor="{aba}"{aba_op} android:pathData="M724 590 L810 494 H586 L518 590 Z"/>',
        f'<path android:fillColor="{caixa}" android:pathData="M296 590 H728 V792 A48 48 0 0 1 680 840 H344 A48 48 0 0 1 296 792 Z"/>',
    ]
    if not mono:
        linhas.append(f'<path android:fillColor="{aba}"{a("0.55")} android:pathData="M296 590 H728 V630 H296 Z"/>')
    linhas.append(f'<path android:fillColor="{arco}"{a("0.9")} android:pathData="{circulos(13 if mono else 11)}"/>')
    cartao_xml = [f'<path android:fillColor="{cartao}" android:pathData="M610 150 H730 L790 210 V340 A26 26 0 0 1 764 366 H636 A26 26 0 0 1 610 340 V176 A26 26 0 0 1 636 150 Z"/>']
    if not mono:
        cartao_xml += [
            f'<path android:fillColor="{detalhe}"{a("0.35")} android:pathData="M730 150 V190 A20 20 0 0 0 750 210 H790 Z"/>',
            f'<path android:fillColor="{detalhe}"{a("0.75")} android:pathData="M652 250 H748 A8 8 0 0 1 748 266 H652 A8 8 0 0 1 652 250 Z"/>',
            f'<path android:fillColor="{detalhe}"{a("0.45")} android:pathData="M652 288 H716 A8 8 0 0 1 716 304 H652 A8 8 0 0 1 652 288 Z"/>',
        ]
    linhas.append('<group android:rotation="16" android:pivotX="690" android:pivotY="250">' + ''.join(cartao_xml) + '</group>')
    return '\n    '.join(linhas)


def vetor(dp, conteudo, extra_ns=''):
    return f'''<?xml version="1.0" encoding="utf-8"?>
<!-- Gerado por android/tools/gerar-icones-android.py; não edite à mão. -->
<vector {NS}{extra_ns}
    android:width="{dp}dp" android:height="{dp}dp"
    android:viewportWidth="1024" android:viewportHeight="1024">
    {conteudo}
</vector>
'''


def centrado(escala, conteudo):
    # Centro do desenho ≈ (512, 495): leva para o centro da tela, na escala pedida.
    return (f'<group android:scaleX="{escala}" android:scaleY="{escala}" android:pivotX="512" android:pivotY="512" '
            f'android:translateY="17">\n    {conteudo}\n    </group>')


def main():
    os.makedirs(RES, exist_ok=True)
    fundo = f'''<?xml version="1.0" encoding="utf-8"?>
<!-- Gerado por android/tools/gerar-icones-android.py; não edite à mão. -->
<vector {NS} {NS_AAPT}
    android:width="108dp" android:height="108dp"
    android:viewportWidth="108" android:viewportHeight="108">
    <path android:pathData="M0,0h108v108h-108z">
        <aapt:attr name="android:fillColor">
            <gradient android:type="linear" android:startX="0" android:startY="0" android:endX="0" android:endY="108">
                <item android:offset="0" android:color="{TOPO}"/>
                <item android:offset="1" android:color="{BASE}"/>
            </gradient>
        </aapt:attr>
    </path>
</vector>
'''
    arquivos = {
        'ic_launcher_background.xml': fundo,
        # Zona segura do ícone adaptativo: 66 de 108 dp.
        'ic_launcher_foreground.xml': vetor(108, centrado(0.64, desenho(CAIXA, ABA, CARTAO, DETALHE, ARCO))),
        'ic_launcher_monochrome.xml': vetor(108, centrado(0.64, desenho('#FFFFFF', '#FFFFFF', '#FFFFFF', '#FFFFFF', '#FFFFFF', mono=True))),
        'ic_stat_tossbox.xml': vetor(24, centrado(1.3, desenho('#FFFFFF', '#FFFFFF', '#FFFFFF', '#FFFFFF', '#FFFFFF', mono=True))),
        'ic_logo.xml': vetor(96, centrado(1.25, desenho(BASE, '#7FB2FF', BASE, '#FFFFFF', BASE))),
    }
    for nome, txt in arquivos.items():
        open(os.path.join(RES, nome), 'w').write(txt)
    print('ok:', ', '.join(arquivos))


if __name__ == '__main__':
    main()
