"""Prueba actualizar.ps1 y el .bat de punta a punta (Windows) contra un servidor en 127.0.0.1 y carpetas temporales.
Uso: python probar-ps1.py <carpeta temporal>   No toca los launchers reales: APPDATA y USERPROFILE se redirigen."""
import hashlib, http.server, json, os, shutil, subprocess, sys, threading
from functools import partial
from pathlib import Path

AQUI = Path(__file__).resolve().parent
T = Path(sys.argv[1]).resolve() / 'neocreate-prueba-ps1'
shutil.rmtree(T, ignore_errors=True)
WEB, APP, USR = T / 'web', T / 'appdata', T / 'usuario'
G = APP / '.minecraft'
for d in (WEB / 'actualizador', G / 'mods', USR): d.mkdir(parents=True)
shutil.copy(AQUI / 'actualizar.ps1', WEB / 'actualizador')

pedidos = []
class H(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_GET(self): pedidos.append(self.path); super().do_GET()
srv = http.server.ThreadingHTTPServer(('127.0.0.1', 0), partial(H, directory=str(WEB)))
threading.Thread(target=srv.serve_forever, daemon=True).start()
REPO = f'http://127.0.0.1:{srv.server_port}'
env = {**os.environ, 'APPDATA': str(APP), 'USERPROFILE': str(USR), 'LOCALAPPDATA': str(T / 'local'), 'NC_REPO': REPO}

def f(ruta, texto, algo='sha512', malo=False, **extra):
    n = hashlib.md5((ruta + texto).encode()).hexdigest()
    (WEB / n).write_text(texto)
    h = hashlib.new(algo, texto.encode()).hexdigest()
    return {'path': ruta, 'url': f'{REPO}/{n}', 'algo': algo, 'hash': '0' * len(h) if malo else h, **extra}

def pack(*files, **extra):
    (WEB / 'cliente.json').write_text(json.dumps({'version': '1.0.0', 'minecraft': '1.21.1', 'neoforge': '21.1.269', **extra, 'files': files}))

def correr(entrada='', bat=False):
    pedidos.clear()
    if bat:  # el .bat real, solo con la dirección cambiada
        t = (AQUI / 'Actualizar NeoCreate.bat').read_bytes().replace(b'https://raw.githubusercontent.com/Jose-5011/neocreate-pack/main', REPO.encode())
        assert REPO.encode() in t
        (T / 'a.bat').write_bytes(t); cmd = ['cmd', '/c', str(T / 'a.bat')]
    else:
        cmd = ['powershell', '-NoProfile', '-ExecutionPolicy', 'Bypass', '-Command',
               f"$w=New-Object Net.WebClient; iex ([Text.Encoding]::UTF8.GetString($w.DownloadData('{REPO}/actualizador/actualizar.ps1')))"]
    r = subprocess.run(cmd, input=entrada.encode(), env=env, capture_output=True, timeout=90, creationflags=subprocess.CREATE_NO_WINDOW)
    return r.returncode, (r.stdout + r.stderr).decode('cp850', 'replace')

def bajados(): return len([p for p in pedidos if not p.endswith(('.json', '.ps1'))])
def lee(r): p = G / r; return p.read_text() if p.is_file() else None
def estado(): return json.loads((G / '.neocreate-actualizador.json').read_text('utf-8-sig'))['files']
fallas = 0
def chk(nombre, bien, salida=''):
    global fallas
    print('  OK   ' if bien else '  FALLA', nombre)
    if not bien: fallas += 1; print(salida)

a, b, c = f('mods/a.jar', 'a1'), f('mods/b.jar', 'b1', 'sha1'), f('mods/c.jar', 'c1', 'sha256')
SRV = {'servidor': {'nombre': 'NeoCreate', 'ip': 'POR-DEFINIR'}}

pack(a, b, c, f('../fuera.txt', 'x'), **SRV); (G / 'mods/mio.jar').write_text('mio')
rc, o = correr('1\nN\n', bat=True)
chk('instalación nueva con el .bat (elige perfil 1, no borra lo ajeno)', [lee(f'mods/{x}.jar') for x in ('a', 'b', 'c', 'mio')] == ['a1', 'b1', 'c1', 'mio'], o)
chk('ruta fuera del perfil ignorada, POR-DEFINIR no crea servers.dat', not (APP / 'fuera.txt').exists() and not (G / 'servers.dat').exists(), o)
chk('perfil recordado en NeoCreate/carpeta.txt y estado guardado', (APP / 'NeoCreate/carpeta.txt').exists() and estado() == ['mods/a.jar', 'mods/b.jar', 'mods/c.jar'], o)
rc, o = correr()
chk('sin cambios: no baja nada', rc == 0 and bajados() == 0, o)
a2 = f('mods/a.jar', 'a2'); pack(a2, b, c); rc, o = correr()
chk('mod actualizado', rc == 0 and lee('mods/a.jar') == 'a2' and bajados() == 1, o)
pack(a2, b); rc, o = correr()
chk('mod retirado se borra; el del jugador sigue', rc == 0 and lee('mods/c.jar') is None and lee('mods/mio.jar') == 'mio', o)
pack(f('mods/a.jar', 'a3', malo=True), b, f('mods/d.jar', 'd', malo=True)); rc, o = correr()
chk('hash malo: sale con 1, conserva el anterior, sin .part ni d.jar', rc == 1 and lee('mods/a.jar') == 'a2' and lee('mods/d.jar') is None and not list((G / 'mods').glob('*.part')), o)
(G / 'options.txt').write_text('jugador')
pack(a2, b, f('options.txt', 'pack', preservar=True), f('config/x/y.toml', 'pack', preservar=True), f('config/../z.txt', 'z', preservar=True)); rc, o = correr()
chk('preservar: respeta el existente, pone el que falta, rechaza ..', rc == 0 and lee('options.txt') == 'jugador' and lee('config/x/y.toml') == 'pack' and lee('z.txt') is None and 'options.txt' not in estado(), o)
bo = {**b, 'opcional': 'bmod'}; pack(a2, bo); lista = G / 'config/neocreate-mods-apagados.txt'; lista.write_text('bmod\n'); rc, o = correr()
chk('opcional apagado queda .disabled sin bajar', rc == 0 and lee('mods/b.jar') is None and lee('mods/b.jar.disabled') == 'b1' and bajados() == 0, o)
lista.write_text(''); rc, o = correr()
chk('opcional encendido se reusa sin bajar', rc == 0 and lee('mods/b.jar') == 'b1' and bajados() == 0, o)

sup = G / '.supercreate-actualizador.json'; est = json.dumps({'version': '1.16.3', 'files': ['mods/b.jar', 'mods/super.jar']}); sup.write_text(est)
(G / 'mods/super.jar').write_text('s'); pack(a2); rc, o = correr()
chk('perfil compartido: b.jar sale del pack pero es de SuperCreate y se queda', rc == 0 and lee('mods/b.jar') == 'b1' and lee('mods/super.jar') == 's' and sup.read_text() == est, o)
(G / '.neocreate-actualizador.json').unlink(); rc, o = correr('S\n')
chk('primera vez diciendo S: borra mio.jar y no los de SuperCreate', rc == 0 and lee('mods/mio.jar') is None and lee('mods/b.jar') == 'b1' and lee('mods/super.jar') == 's', o)
pack(a2, c); correr(); sup.write_text('{"version":'); pack(a2); rc, o = correr()
chk('estado de SuperCreate ilegible: no borra nada', rc == 0 and lee('mods/c.jar') == 'c1', o)

srv.shutdown(); shutil.rmtree(T, ignore_errors=True)
print('TODO BIEN' if not fallas else f'{fallas} FALLAS'); sys.exit(bool(fallas))
