#!/bin/bash
# Pinta la ventana de progreso en ../capturas/ sin abrirla. Uso: ./capturar.sh   (antes: ./build.sh)
set -e
cd "$(dirname "$0")"
JB=${JAVA_HOME:+$JAVA_HOME/bin/}
mkdir -p ../capturas
"${JB}java" -Djava.awt.headless=true -Dfile.encoding=UTF-8 -cp build/clases/nucleo prueba/Captura.java ../capturas
