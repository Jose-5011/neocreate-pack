#!/bin/bash
# Pruebas de la lanzadera + núcleo sin pantalla, en Linux o en Git Bash (Windows). Uso: ./probar.sh   (antes: ./build.sh)
# NC_TMP: carpeta temporal (por defecto /tmp). En Windows nunca abre la ventana.
set -u
cd "$(dirname "$0")"
JH=${JAVA_HOME:?pon JAVA_HOME con un JDK 21}
JAVA=$JH/bin/java
T=${NC_TMP:-/tmp}/neocreate-prueba-actualizador
PY=$(for p in python3 python py; do $p -I -c 'import sys;print(sys.executable)' 2>/dev/null && break; done | tr -d '\r')
[ -n "$PY" ] || { echo "Falta Python 3"; exit 1; }
rm -rf $T; mkdir -p $T/web $T/clases
WIN=; SALIDA="-Dstdout.encoding=UTF-8"; U=file://$T
if command -v cygpath >/dev/null; then # Java para Windows no entiende /tmp ni /c/...
  WIN=1; T=$(cygpath -m $T); U=file:///$T; SALIDA="$SALIDA -Dneocreate.sinVentana=true"; export MSYS2_ARG_CONV_EXCL='*'
fi
$JH/bin/javac --release 21 -d $T/clases prueba/Falso.java
B=$T/build; mkdir -p $B; cp build/*.jar $B/ || exit 1   # copia: así la ruta no tiene espacios
fallos=0
ok()  { echo "  OK   $1"; }
mal() { echo "  FALLA $1"; fallos=$((fallos+1)); }
chk() { if eval "$2"; then ok "$1"; else mal "$1"; fi; }

# Archivos falsos del "pack"
for n in a b c; do echo "contenido $n" > $T/web/$n.jar; done
h() { sha1sum $1 | cut -d' ' -f1; }
sha() { sha256sum $1 | cut -d' ' -f1; }
cp $B/nucleo.jar $T/web/nucleo-1.jar
# Un núcleo "nuevo" distinto (mismo código + archivo extra) para el caso 7
mkdir -p $T/n2 && (cd $T/n2 && unzip -q $B/nucleo.jar && echo x > extra.txt && $JH/bin/jar --create --file $T/web/nucleo-2.jar -C . .)

manifiesto() { # $1=archivo de salida $2..=lista de jars del pack  ;  núcleo según $NUC
  local out=$1; shift; local fs="" sep=""
  for n in "$@"; do fs="$fs$sep{\"path\":\"mods/$n.jar\",\"url\":\"$U/web/$n.jar\",\"algo\":\"sha1\",\"hash\":\"${HASH_MALO:-$(h $T/web/$n.jar)}\"}"; sep=","; done
  cat > $out <<J
{"version":"9.9.9","minecraft":"1.21.1","neoforge":"21.1.269",
 "nucleo":{"version":"$NUC","url":"$U/web/nucleo-$NUC.jar","sha256":"$(sha $T/web/nucleo-$NUC.jar)"},
 "files":[$fs]}
J
}
correr() { # $1=gameDir ; imprime la salida del juego
  mkdir -p $1
  $JAVA $SALIDA ${PROP:-} -Djava.awt.headless=true -Dneocreate.pruebas=true -Dneocreate.manifiesto=$U/cliente.json -javaagent:$B/neocreate-actualizador.jar \
    -cp $T/clases Falso --gameDir $1 2>&1
}
log() { cat $1/.neocreate/actualizador.log; }

echo "== Caso 1: instalación limpia"
NUC=1; manifiesto $T/cliente.json a b c
G=$T/g1; out=$(correr $G)
chk "el juego arrancó" '[[ $out == *"JUEGO ARRANCÓ"* ]]'
chk "mods a b c instalados" '[[ $out == *"MODS: a.jar b.jar c.jar"* ]]'
chk "estado guardado" 'grep -q "mods/a.jar" $G/.neocreate-actualizador.json'
chk "núcleo en .neocreate" '[ -f $G/.neocreate/nucleo-1.jar ] && [ -f $G/.neocreate/cliente.json ]'

echo "== Caso 2: segunda corrida sin cambios"
n0=$(grep -c "bajado" $G/.neocreate/actualizador.log)
out=$(correr $G)
chk "no bajó nada nuevo" '[ $(grep -c "bajado" $G/.neocreate/actualizador.log) = $n0 ]'
chk "el juego arrancó" '[[ $out == *"JUEGO ARRANCÓ"* ]]'

echo "== Caso 3: quitar un archivo del manifiesto lo borra"
manifiesto $T/cliente.json a b
out=$(correr $G)
chk "c.jar borrado" '[ ! -e $G/mods/c.jar ] && [ -e $G/mods/a.jar ]'
chk "log dice 1 quitados" 'log $G | grep -q "0 nuevos, 1 quitados"'

echo "== Caso 4: jar ajeno sin estado se aparta"
G4=$T/g4; mkdir -p $G4/mods $G4/.neocreate; echo ajeno > $G4/mods/otro.jar; echo nota > $G4/mods/leeme.txt
touch $G4/.neocreate/perfil-neocreate   # marcador que deja el instalador
out=$(correr $G4)
chk "otro.jar en _desactivados_neocreate" '[ -f $G4/mods/_desactivados_neocreate/otro.jar ] && [ ! -e $G4/mods/otro.jar ]'
chk "leeme.txt intacto, pack instalado" '[ -f $G4/mods/leeme.txt ] && [ -f $G4/mods/a.jar ]'

echo "== Caso 4b: sin marcador del instalador no se mueve nada ajeno"
G4b=$T/g4b; mkdir -p $G4b/mods; echo ajeno > $G4b/mods/otro.jar
out=$(correr $G4b)
chk "otro.jar sigue en mods/, pack instalado" '[ -f $G4b/mods/otro.jar ] && [ ! -d $G4b/mods/_desactivados_neocreate ] && [ -f $G4b/mods/a.jar ]'
chk "el log lo menciona" 'log $G4b | grep -q "ajeno (no se toca"'

echo "== Caso 5: hash malo no reemplaza y el juego arranca"
G5=$T/g5; mkdir -p $G5/mods; echo viejo > $G5/mods/a.jar
HASH_MALO=0000000000000000000000000000000000000000 manifiesto $T/cliente.json a
out=$(correr $G5)
chk "el juego arrancó" '[[ $out == *"JUEGO ARRANCÓ"* ]]'
chk "a.jar conserva su contenido" '[ "$(cat $G5/mods/a.jar)" = viejo ]'
chk "sin .part sobrante" '[ -z "$(ls $G5/mods/*.part 2>/dev/null)" ]'
chk "log registra el fallo" 'log $G5 | grep -q "FALLÓ mods/a.jar"'

echo "== Caso 6: manifiesto inaccesible, usa caché"
manifiesto $T/cliente.json a b
G6=$T/g6; correr $G6 >/dev/null
rm -f $G6/mods/b.jar $T/cliente.json   # el manifiesto ya no existe
out=$(correr $G6)
chk "el juego arrancó" '[[ $out == *"JUEGO ARRANCÓ"* ]]'
chk "usó el caché y repuso b.jar" '[ -f $G6/mods/b.jar ] && log $G6 | grep -q "se usa el caché"'
rm -rf $G6/.neocreate/cliente.json; out=$(correr $G6)
chk "sin caché tampoco: arranca igual" '[[ $out == *"JUEGO ARRANCÓ"* ]]'

echo "== Caso 7: núcleo nuevo en el manifiesto"
NUC=1; manifiesto $T/cliente.json a b; G7=$T/g7; correr $G7 >/dev/null
NUC=2; manifiesto $T/cliente.json a b; out=$(correr $G7)
chk "nucleo-2 bajado y nucleo-1 borrado" '[ -f $G7/.neocreate/nucleo-2.jar ] && [ ! -e $G7/.neocreate/nucleo-1.jar ]'
chk "el juego arrancó" '[[ $out == *"JUEGO ARRANCÓ"* ]]'
chk "el núcleo nuevo se usó (y sincronizó)" 'log $G7 | grep -q "Bajando núcleo 2" && [ $(log $G7 | grep -c "\[nucleo\] Pack") = 2 ]'

echo "== Caso 8: archivo que no se puede borrar/reemplazar no aborta la sincronización"
NUC=1; manifiesto $T/cliente.json a b c; G8=$T/g8; correr $G8 >/dev/null
manifiesto $T/cliente.json a b
rm -f $G8/mods/c.jar; mkdir -p $G8/mods/c.jar; echo x > $G8/mods/c.jar/dentro   # c.jar "bloqueado": ahora es un directorio con contenido
echo '{"version":"9.9.9","files":["mods/a.jar","mods/b.jar","mods/c.jar"]}' > $G8/.neocreate-actualizador.json
rm -f $G8/mods/b.jar
out=$(correr $G8)
chk "el juego arrancó y repuso b.jar" '[[ $out == *"JUEGO ARRANCÓ"* ]] && [ -f $G8/mods/b.jar ]'
chk "el log registra que no pudo quitar c.jar" 'log $G8 | grep -q "no pude quitar mods/c.jar"'
rm -f $G8/mods/c.jar/dentro   # se "desbloquea": la próxima vez sí debe quitarlo
out=$(correr $G8)
chk "c.jar no se olvida: se quita al volver a abrir" '[ ! -e $G8/mods/c.jar ] && [ -f $G8/mods/a.jar ] && log $G8 | grep -q "Repaso: todo bien"'
G8b=$T/g8b; mkdir -p $G8b/mods/a.jar; echo x > $G8b/mods/a.jar/dentro   # a.jar del pack no se puede reemplazar
manifiesto $T/cliente.json a b
out=$(correr $G8b)
chk "a.jar falla pero b.jar se instala y el juego arranca" '[[ $out == *"JUEGO ARRANCÓ"* ]] && [ -f $G8b/mods/b.jar ] && log $G8b | grep -q "FALLÓ mods/a.jar"'

echo "== Caso 9: descarga que se estanca se cancela y el juego sigue"
cat > $T/lento.py <<'P'
import http.server, sys, time
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200); self.send_header("Content-Length", "100000"); self.end_headers()
        self.wfile.write(b"x" * 500); self.wfile.flush(); time.sleep(120)
    def log_message(self, *a): pass
http.server.ThreadingHTTPServer(("127.0.0.1", int(sys.argv[1])), H).serve_forever()
P
"$PY" $T/lento.py 18765 & SP=$!
sleep 1
NUC=1; manifiesto $T/cliente.json a
sed -i 's#"files":\[#"files":[{"path":"mods/lento.jar","url":"http://127.0.0.1:18765/lento.jar","algo":"sha1","hash":"0000000000000000000000000000000000000000"},#' $T/cliente.json
G9=$T/g9; t1=$(date +%s)
PROP="-Dneocreate.sinAvanceSeg=3" out=$(correr $G9)
t2=$(date +%s); kill $SP 2>/dev/null
chk "el juego arrancó en menos de 30 s" '[[ $out == *"JUEGO ARRANCÓ"* ]] && [ $((t2-t1)) -lt 30 ]'
chk "lento.jar falló por estancamiento, a.jar sí se instaló" 'log $G9 | grep -q "cancelada una descarga: sin avance" && log $G9 | grep -q "FALLÓ mods/lento.jar" && [ -f $G9/mods/a.jar ] && [ ! -e $G9/mods/lento.jar.part ]'

echo "== Caso 10: http:// y file:// fuera de pruebas se rechazan"
NUC=1; manifiesto $T/cliente.json a; G10=$T/g10; mkdir -p $G10
out=$($JAVA $SALIDA -Djava.awt.headless=true -Dneocreate.manifiesto=$U/cliente.json -javaagent:$B/neocreate-actualizador.jar -cp $T/clases Falso --gameDir $G10 2>&1)
chk "el juego arrancó sin tocar nada" '[[ $out == *"JUEGO ARRANCÓ"* ]] && [ ! -e $G10/mods/a.jar ] && log $G10 | grep -q "URL no permitida"'

if [ -n "$WIN" ]; then echo "== Caso 11: omitido en Windows (abriría la ventana de verdad)"; else
echo "== Caso 11: ventana sin pantalla utilizable no tumba nada"
G11=$T/g11; mkdir -p $G11
out=$(DISPLAY=:99 correr $G11)   # DISPLAY falso: se lanza el proceso de la ventana y este muere sin servidor X
chk "el juego arrancó, a.jar instalado, progreso en consola" '[[ $out == *"JUEGO ARRANCÓ"* ]] && [ -f $G11/mods/a.jar ] && [[ $out == *"[NeoCreate] Bajando"* ]]'
chk "sin procesos Ventana huérfanos" '! pgrep -f mx.neocreate.actualizador.Ventana >/dev/null'
fi

echo "== Caso 12: núcleo nuevo no bajable -> plan B solo con sha verificado"
NUC=1; manifiesto $T/cliente.json a; G12=$T/g12; correr $G12 >/dev/null   # deja nucleo-1.jar + .sha256
NUC=2; manifiesto $T/cliente.json a; mv $T/web/nucleo-2.jar $T/web/nucleo-2.jar.bak
out=$(correr $G12)
chk "usó nucleo-1 verificado" '[[ $out == *"JUEGO ARRANCÓ"* ]] && log $G12 | grep -q "Plan B: uso el núcleo 1"'
echo corrupto >> $G12/.neocreate/nucleo-1.jar
out=$(correr $G12)
chk "nucleo-1 alterado se descarta" '[[ $out == *"JUEGO ARRANCÓ"* ]] && log $G12 | grep -q "descarto nucleo-1.jar"'
mv $T/web/nucleo-2.jar.bak $T/web/nucleo-2.jar

echo "== Caso 13: ajustes iniciales (preservar) solo si faltan, nunca se pisan ni borran"
echo "renderDistance:8" > $T/web/op.txt; mkdir -p $T/web/c; echo "x=1" > $T/web/c/dh.toml
pre() { echo "{\"path\":\"$1\",\"url\":\"$U${2#$T}\",\"algo\":\"sha256\",\"hash\":\"$(sha $2)\",\"preservar\":true}"; }
NUC=1; manifiesto $T/cliente.json a
"$PY" -I - $T/cliente.json "$(pre options.txt $T/web/op.txt)" "$(pre config/DH/dh.toml $T/web/c/dh.toml)" "$(pre ../fuera.txt $T/web/op.txt)" "$(pre config/../../fuera2.txt $T/web/op.txt)" <<'P'
import json,sys; j=json.load(open(sys.argv[1])); j['files']+= [json.loads(x) for x in sys.argv[2:]]; json.dump(j,open(sys.argv[1],'w'))
P
G13=$T/g13; out=$(correr $G13)
chk "options.txt y config puestos" '[ -f $G13/options.txt ] && [ -f $G13/config/DH/dh.toml ] && [[ $out == *"JUEGO ARRANCÓ"* ]]'
chk "rutas con .. ignoradas" '[ ! -e $T/fuera.txt ] && [ ! -e $T/fuera2.txt ] && [ ! -e $G13/../fuera.txt ]'
chk "no van al estado" '! grep -q "options.txt" $G13/.neocreate-actualizador.json'
echo "renderDistance:20" > $G13/options.txt
out=$(correr $G13)
chk "cambio del jugador respetado" 'grep -q "renderDistance:20" $G13/options.txt'
manifiesto $T/cliente.json a; out=$(correr $G13)
chk "sacarlo del pack no lo borra" '[ -f $G13/options.txt ] && [ -f $G13/config/DH/dh.toml ]'

echo "== Caso 14: mods opcionales apagados por el jugador"
opc() { "$PY" -I -c "import json,sys;j=json.load(open(sys.argv[1]));[f.update(opcional='bmod') for f in j['files'] if f['path']=='mods/b.jar'];json.dump(j,open(sys.argv[1],'w'))" $T/cliente.json; }
NUC=1; manifiesto $T/cliente.json a b; opc
G14=$T/g14; out=$(correr $G14)
chk "b instalado encendido" '[ -f $G14/mods/b.jar ]'
mkdir -p $G14/config; echo bmod > $G14/config/neocreate-mods-apagados.txt
n0=$(grep -c "bajado" $G14/.neocreate/actualizador.log)
out=$(correr $G14)
chk "b apagado (.disabled) y el juego no lo ve" '[ ! -e $G14/mods/b.jar ] && [ -f $G14/mods/b.jar.disabled ] && ! [[ $out =~ b\.jar($|[[:space:]]) ]]'
out=$(correr $G14)
chk "apagado no se vuelve a bajar" '[ $(grep -c "bajado" $G14/.neocreate/actualizador.log) = $n0 ] && [ ! -e $G14/mods/b.jar ]'
: > $G14/config/neocreate-mods-apagados.txt
out=$(correr $G14)
chk "encendido reusa el jar sin bajar" '[ -f $G14/mods/b.jar ] && [ ! -e $G14/mods/b.jar.disabled ] && [ $(grep -c "bajado" $G14/.neocreate/actualizador.log) = $n0 ]'
echo bmod > $G14/config/neocreate-mods-apagados.txt; out=$(correr $G14)
manifiesto $T/cliente.json a; out=$(correr $G14)
chk "si sale del pack se borra también apagado" '[ ! -e $G14/mods/b.jar.disabled ] && [ ! -e $G14/mods/b.jar ]'

echo "== Caso 15: servidor en la lista de Multijugador (conserva la lista del jugador, no duplica)"
G15=$T/g15; mkdir -p $G15
"$PY" - $G15/servers.dat <<'P'
import struct,sys
s=lambda x:struct.pack('>H',len(x))+x.encode()
srv=b'\x08'+s('name')+s('Otro')+b'\x08'+s('ip')+s('mc.ejemplo.com')+b'\x01'+s('acceptTextures')+b'\x01'+b'\x00'
open(sys.argv[1],'wb').write(b'\x0a'+s('')+b'\x09'+s('servers')+b'\x0a'+struct.pack('>i',1)+srv+b'\x00')
P
NUC=1; manifiesto $T/cliente.json a
sed -i 's|"files":|"servidor":{"nombre":"NeoCreate","ip":"x.tun.ply.gg"},"files":|' $T/cliente.json
leer() { "$PY" - $1 <<'P' | tr -d '\r'
import struct,sys
d=open(sys.argv[1],'rb').read();p=0
def rd(n):
    global p;b=d[p:p+n];p+=n;return b
def s():
    n=struct.unpack('>H',rd(2))[0];return rd(n).decode()
def v(t):
    if t==1:return rd(1)[0]
    if t==8:return s()
    if t==9:
        e=rd(1)[0];n=struct.unpack('>i',rd(4))[0];return [v(e) for _ in range(n)]
    if t==10:
        o={}
        while True:
            q=rd(1)[0]
            if q==0:return o
            k=s();o[k]=v(q)
rd(1);s();print([(x['name'],x['ip'],x.get('acceptTextures')) for x in v(10)['servers']],len(d)-p)
P
}
out=$(correr $G15); l1=$(leer $G15/servers.dat)
chk "agregado primero y conserva el otro" '[[ $l1 == "[('"'"'NeoCreate'"'"', '"'"'x.tun.ply.gg'"'"', None), ('"'"'Otro'"'"', '"'"'mc.ejemplo.com'"'"', 1)] 0" ]]'
chk "respaldo creado" '[ -f $G15/servers.dat.bak-neocreate ]'
out=$(correr $G15)
chk "segunda vez no duplica" '[ "$(leer $G15/servers.dat)" = "$l1" ]'
chk "el juego arrancó" '[[ $out == *"JUEGO ARRANCÓ"* ]]'
G15b=$T/g15b; out=$(correr $G15b)
chk "sin servers.dat lo crea" '[[ "$(leer $G15b/servers.dat)" == *NeoCreate* ]]'
mkdir -p $T/g15c; echo basura > $T/g15c/servers.dat; out=$(correr $T/g15c)
chk "archivo roto: no lo toca y el juego arranca" '[ "$(cat $T/g15c/servers.dat)" = basura ] && [[ $out == *"JUEGO ARRANCÓ"* ]]'

echo "== Caso 16: servidor POR-DEFINIR o ausente no toca servers.dat"
NUC=1; manifiesto $T/cliente.json a
sed -i 's|"files":|"servidor":{"nombre":"NeoCreate","ip":"POR-DEFINIR"},"files":|' $T/cliente.json
G16=$T/g16; out=$(correr $G16)
chk "sin servers.dat no lo crea y sincroniza" '[ ! -e $G16/servers.dat ] && [ -f $G16/mods/a.jar ] && [[ $out == *"JUEGO ARRANCÓ"* ]]'
cp $G15/servers.dat $G16/servers.dat; out=$(correr $G16)
chk "servers.dat existente queda idéntico y sin respaldo" 'cmp -s $G15/servers.dat $G16/servers.dat && [ ! -e $G16/servers.dat.bak-neocreate ]'
manifiesto $T/cliente.json a; out=$(correr $G16)
chk "sin campo servidor: igual, sin errores en la bitácora" 'cmp -s $G15/servers.dat $G16/servers.dat && ! log $G16 | grep -qi "error\|no pude"'

echo "== Caso 17: perfil compartido con SuperCreate"
manifiesto $T/cliente.json a
G17=$T/g17; mkdir -p $G17/mods $G17/.neocreate; touch $G17/.neocreate/perfil-neocreate
echo s > $G17/mods/super.jar; echo x > $G17/mods/otro.jar
echo '{"version":"1.16.3","files":["mods/super.jar","mods/b.jar"]}' > $G17/.supercreate-actualizador.json; cp $G17/.supercreate-actualizador.json $T/super.json
out=$(correr $G17)
chk "primera vez: super.jar se queda, otro.jar se aparta" '[ -f $G17/mods/super.jar ] && [ -f $G17/mods/_desactivados_neocreate/otro.jar ] && [ -f $G17/mods/a.jar ]'
manifiesto $T/cliente.json a b c; out=$(correr $G17)
manifiesto $T/cliente.json a; out=$(correr $G17)
chk "sale del pack: b.jar (también de SuperCreate) se queda, c.jar se borra" '[ -f $G17/mods/b.jar ] && [ ! -e $G17/mods/c.jar ] && [ -f $G17/mods/super.jar ]'
chk "el estado de SuperCreate no cambia" 'cmp -s $T/super.json $G17/.supercreate-actualizador.json'
G17b=$T/g17b; mkdir -p $G17b/mods $G17b/.neocreate; touch $G17b/.neocreate/perfil-neocreate; echo x > $G17b/mods/otro.jar
echo '{"version":' > $G17b/.supercreate-actualizador.json; out=$(correr $G17b)
chk "estado de SuperCreate ilegible: no aparta nada, instala y arranca" '[ -f $G17b/mods/otro.jar ] && [ -f $G17b/mods/a.jar ] && [[ $out == *"JUEGO ARRANCÓ"* ]]'

echo "== Caso 18: un tropiezo pasajero del servidor de descargas se reintenta"
cat > $T/tropieza.py <<'P'
import http.server, sys
n = 0
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        global n; n += 1
        self.send_response(500 if n <= int(sys.argv[3]) else 200); self.end_headers()
        if n > int(sys.argv[3]): self.wfile.write(open(sys.argv[2], "rb").read())
    def log_message(self, *a): pass
http.server.ThreadingHTTPServer(("127.0.0.1", int(sys.argv[1])), H).serve_forever()
P
"$PY" $T/tropieza.py 18766 $T/web/a.jar 2 & SP=$!
sleep 1
NUC=1; manifiesto $T/cliente.json a
sed -i "s#$U/web/a.jar#http://127.0.0.1:18766/a.jar#" $T/cliente.json
G18=$T/g18; out=$(correr $G18); kill $SP 2>/dev/null
chk "dos errores 500 y a la tercera queda instalado" '[ -f $G18/mods/a.jar ] && [ $(log $G18 | grep -c "intento .* HTTP 500") = 2 ] && log $G18 | grep -q "1 nuevos, 0 quitados, 0 fallos"'

echo "== Caso 19: el repaso final corrige lo que falló en la primera pasada"
"$PY" $T/tropieza.py 18767 $T/web/a.jar 3 & SP=$!
sleep 1
NUC=1; manifiesto $T/cliente.json a b
sed -i "s#$U/web/a.jar#http://127.0.0.1:18767/a.jar#" $T/cliente.json
G19=$T/g19; out=$(correr $G19); kill $SP 2>/dev/null
chk "falló sus 3 intentos y el repaso lo instaló" 'log $G19 | grep -q "FALLÓ mods/a.jar" && log $G19 | grep -q "Repaso: 1 archivo(s) mal" && log $G19 | grep -q "Repaso: todo bien" && [ "$(h $G19/mods/a.jar)" = "$(h $T/web/a.jar)" ] && log $G19 | grep -q "2 nuevos, 0 quitados, 0 fallos"'
out=$(correr $G19)
chk "sin cambios no repasa de más" '[ $(log $G19 | grep -c "Repaso: todo bien") = 1 ]'

echo "== Extra: soloRevisar cuenta sin bajar"
manifiesto $T/cliente.json a b
out=$(PROP="-Dneocreate.soloRevisar=true" correr $T/real)
echo "  $out" | head -3
chk "lista 2 archivos sin bajar" '[[ $out == *"soloRevisar: pack 9.9.9, 2 archivos, se bajarían 2"* ]] && [ -z "$(ls $T/real/mods 2>/dev/null)" ]'

rm -rf $T
[ $fallos = 0 ] && echo "TODO BIEN" || { echo "$fallos FALLAS"; exit 1; }
