# Actualizador Java (agente)

Dos jars: `neocreate-actualizador.jar` (lanzadera, `-javaagent`, casi no cambia) y `nucleo.jar` (sincroniza y muestra la ventana; la lanzadera lo baja según `cliente.json`, así se autoactualiza).

- Compilar: `./build.sh` (JDK 21; usa `JAVA_HOME` si `javac` no está en el PATH). Deja los jars en `build/`.
- Probar (sin pantalla; Linux o Git Bash en Windows, con Python 3): `./probar.sh`. `./capturar.sh` pinta la ventana en `../capturas/` sin abrirla. `python ../probar-ps1.py <carpeta temporal>` prueba `actualizar.ps1` y el `.bat` en Windows.
- Publicar: sube los dos jars a la release `actualizador-v<version>` (versiones en `versiones.json`), luego `python3 tools/cliente-json.py` y push. Si cambias el núcleo, sube su `version` en `versiones.json`.
- Uso: el launcher lleva `-javaagent:<gameDir>/neocreate-actualizador.jar`. Bitácora y núcleo en `<gameDir>/.neocreate/`.
- La ventana de progreso corre en un proceso aparte (`mx.neocreate.actualizador.Ventana`, con `javaw`); dentro del juego no se toca AWT. Sin ventana en Mac ni en Linux sin `DISPLAY`.
- Si `cliente.json` trae `servidor` ({nombre, ip}), el núcleo lo pone al principio de `servers.dat` cuando esa IP no está (conserva el resto, respaldo `servers.dat.bak-neocreate`; un archivo ilegible no se toca). Código en `Servidores.java`. Con `"ip": "POR-DEFINIR"` (dirección aún desconocida) no se toca `servers.dat`.
- Los jars ajenos de `mods/` solo se apartan en la primera corrida si existe `<gameDir>/.neocreate/perfil-neocreate` (lo crea el instalador). Si SuperCreate usa el mismo perfil, lo que registró en `.supercreate-actualizador.json` no se quita ni se aparta.
- Propiedades: `-Dneocreate.manifiesto=URL|file://…` (otro cliente.json), `-Dneocreate.soloRevisar=true` (solo cuenta lo que bajaría), `-Dneocreate.sinVentana=true`, `-Dneocreate.pruebas=true` (permite `file://` y `http://127.0.0.1`; si no, solo `https://`), `-Dneocreate.sinAvanceSeg=N` (segundos sin avance para cancelar una descarga; 60 por defecto).
