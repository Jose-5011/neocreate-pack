#!/bin/bash
# Compila los dos jars en build/. Uso: ./build.sh   (JAVA_HOME opcional)
set -e
cd "$(dirname "$0")"
JB=${JAVA_HOME:+$JAVA_HOME/bin/}
rm -rf build && mkdir -p build/clases/nucleo build/clases/lanzadera
${JB}javac --release 21 -Xlint:all -d build/clases/nucleo src/mx/neocreate/actualizador/*.java
${JB}javac --release 21 -Xlint:all -d build/clases/lanzadera src/mx/neocreate/lanzadera/*.java
# fecha fija en el jar para que el mismo código dé el mismo sha256
${JB}jar --create --date 2026-01-01T00:00:00Z --file build/nucleo.jar -C build/clases/nucleo .
printf 'Premain-Class: mx.neocreate.lanzadera.Lanzadera\n' > build/manifest.txt
${JB}jar --create --date 2026-01-01T00:00:00Z --file build/neocreate-actualizador.jar --manifest build/manifest.txt -C build/clases/lanzadera .
sha256sum build/*.jar
# Arranque desde mods/ (CurseForge). LIBS: carpeta libraries de un NeoForge 21.1 instalado; sin ella se omite.
if [ -n "${LIBS:-}" ]; then
  SEP=:; command -v cygpath >/dev/null && SEP=';'
  CP=$(find "$LIBS/cpw/mods/modlauncher" "$LIBS/net/sf/jopt-simple" -name '*.jar' | tr '\n' "$SEP")
  mkdir -p build/clases/arranque
  ${JB}javac --release 21 -cp "build/clases/lanzadera$SEP$CP" -d build/clases/arranque src/mx/neocreate/arranque/*.java
  cp -r build/clases/lanzadera/mx build/clases/arranque/
  ${JB}jar --create --date 2026-01-01T00:00:00Z --file build/neocreate-arranque.jar -C build/clases/arranque . -C recursos-arranque .
  sha256sum build/neocreate-arranque.jar
fi
