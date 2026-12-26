#!/usr/bin/env python3
"""Gera os ícones do Tossbox em todos os temas (SVG). PNGs: rode brand/fonte/renderizar.sh."""
import os

AQUI = os.path.dirname(os.path.abspath(__file__))
SAIDA = os.path.join(AQUI, '..', 'icons')

# tema: (fundo topo, fundo base, caixa, aba, cartão, detalhe do cartão, arco)
TEMAS = {
    'azul':    ('#45A8FF', '#1A5BE8', '#FFFFFF', '#DDEBFF', '#FFFFFF', '#1A5BE8', '#FFFFFF'),
    'laranja': ('#FFB547', '#F0620F', '#FFFFFF', '#FFE7CC', '#FFFFFF', '#F0620F', '#FFFFFF'),
    'verde':   ('#4FD884', '#0F9A5B', '#FFFFFF', '#D9F7E5', '#FFFFFF', '#0F9A5B', '#FFFFFF'),
    'roxo':    ('#B585FF', '#6634E2', '#FFFFFF', '#EBDFFF', '#FFFFFF', '#6634E2', '#FFFFFF'),
    'rosa':    ('#FF86B8', '#DE2F6E', '#FFFFFF', '#FFDDEA', '#FFFFFF', '#DE2F6E', '#FFFFFF'),
    'grafite': ('#3D4350', '#15171C', '#FFFFFF', '#C9D0DC', '#45A8FF', '#FFFFFF', '#45A8FF'),
    'claro':   ('#FFFFFF', '#E6EBF2', '#1A5BE8', '#7FB2FF', '#1A5BE8', '#FFFFFF', '#1A5BE8'),
}

def desenho(caixa, aba, cartao, detalhe, arco, sombra=True):
    s = '<g filter="url(#s)">' if sombra else '<g>'
    return f'''{s}
  <path d="M300 590 L214 494 H438 L506 590 Z" fill="{aba}"/>
  <path d="M724 590 L810 494 H586 L518 590 Z" fill="{aba}"/>
  <path d="M296 590 H728 V792 A48 48 0 0 1 680 840 H344 A48 48 0 0 1 296 792 Z" fill="{caixa}"/>
  <path d="M296 590 H728 V630 H296 Z" fill="{aba}" opacity=".55"/>
  <path d="M432 548 C 420 400 500 300 600 268" fill="none" stroke="{arco}" stroke-width="22" stroke-linecap="round" stroke-dasharray="2 46" opacity=".9"/>
  <g transform="rotate(16 690 250)">
    <path d="M610 150 H730 L790 210 V340 A26 26 0 0 1 764 366 H636 A26 26 0 0 1 610 340 V176 A26 26 0 0 1 636 150 Z" fill="{cartao}"/>
    <path d="M730 150 V190 A20 20 0 0 0 750 210 H790 Z" fill="{detalhe}" opacity=".35"/>
    <rect x="644" y="250" width="112" height="16" rx="8" fill="{detalhe}" opacity=".75"/>
    <rect x="644" y="288" width="80" height="16" rx="8" fill="{detalhe}" opacity=".45"/>
  </g>
</g>'''

DEFS_SOMBRA = '<filter id="s" x="-10%" y="-10%" width="120%" height="130%"><feDropShadow dx="0" dy="14" stdDeviation="16" flood-color="#000" flood-opacity=".22"/></filter>'

def icone(nome, t):
    topo, base, caixa, aba, cartao, detalhe, arco = t
    borda = '<rect x="40.5" y="40.5" width="943" height="943" rx="219.5" fill="none" stroke="#000" stroke-opacity=".08"/>' if nome == 'claro' else ''
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="1024" height="1024">
<title>Tossbox</title>
<defs>
<linearGradient id="f" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="{topo}"/><stop offset="1" stop-color="{base}"/></linearGradient>
{DEFS_SOMBRA}
</defs>
<rect x="40" y="40" width="944" height="944" rx="220" fill="url(#f)"/>
{borda}
{desenho(caixa, aba, cartao, detalhe, arco)}
</svg>
'''

def simbolo(nome, cor):
    """Versão monocromática, sem fundo, para temas de ícones simbólicos e barras do sistema."""
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" width="1024" height="1024">
<title>Tossbox</title>
<g fill="{cor}">
  <path d="M300 590 L214 494 H438 L506 590 Z" opacity=".6"/>
  <path d="M724 590 L810 494 H586 L518 590 Z" opacity=".6"/>
  <path d="M296 590 H728 V792 A48 48 0 0 1 680 840 H344 A48 48 0 0 1 296 792 Z"/>
  <g transform="rotate(16 690 250)">
    <path d="M610 150 H730 L790 210 V340 A26 26 0 0 1 764 366 H636 A26 26 0 0 1 610 340 V176 A26 26 0 0 1 636 150 Z"/>
  </g>
</g>
<path d="M432 548 C 420 400 500 300 600 268" fill="none" stroke="{cor}" stroke-width="26" stroke-linecap="round" stroke-dasharray="2 50"/>
</svg>
'''

def main():
    os.makedirs(SAIDA, exist_ok=True)
    for nome, t in TEMAS.items():
        d = os.path.join(SAIDA, nome); os.makedirs(d, exist_ok=True)
        open(os.path.join(d, f'tossbox-{nome}.svg'), 'w').write(icone(nome, t))
    for nome, cor in (('mono-escuro', '#1D1D1F'), ('mono-claro', '#FFFFFF')):
        d = os.path.join(SAIDA, nome); os.makedirs(d, exist_ok=True)
        open(os.path.join(d, f'tossbox-{nome}.svg'), 'w').write(simbolo(nome, cor))
    print('ok:', ', '.join(list(TEMAS) + ['mono-escuro', 'mono-claro']))

if __name__ == '__main__':
    main()
