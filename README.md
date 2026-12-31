# NeoCreate: pack de jugadores

> **En pruebas.** El pack está completo, pero falta confirmarlo dentro del juego.

Pack del servidor **NeoCreate** (Minecraft 1.21.1 · NeoForge 21.1.269).
Se actualiza solo: al darle **Jugar**, baja únicamente lo que cambió.

## Instalar (una sola vez)
1. Descarga **NeoCreate-Instalador.exe** de *Releases* y ábrelo.
2. Elige tu launcher: oficial, Prism, CurseForge u otra carpeta.
3. Elige la memoria: 6 GB como mínimo, 8 GB recomendado.
   En **CurseForge** son dos pasos: importa el .zip del Escritorio, cierra CurseForge y pulsa *Ya lo importé* en el instalador. Sin eso, el juego abre sin mods.
4. Abre el perfil **NeoCreate** y dale Jugar. La primera vez tarda, porque baja todos los mods.

Windows puede avisar "editor desconocido" porque el instalador no está firmado: *Más información → Ejecutar de todas formas*.
En Linux y Mac hay una versión de texto en el mismo lugar.

## Alternativa sin instalador (Windows)
1. Crea un perfil de Minecraft **1.21.1** con **NeoForge 21.1.269**.
2. Abre `Actualizar NeoCreate.bat` antes de jugar. La primera vez pregunta en qué perfil instalar.

Usa un perfil solo para NeoCreate. Tus otros mods no se tocan: el actualizador borra únicamente lo que él instaló.

## Teclas del servidor
El pack incluye el conjunto **neocreate** para Keybind Atlas. No cambia tus teclas: elígelo en *Keybind sets* si lo quieres, y guarda antes las tuyas.

## Mantenimiento
1. Agrega o cambia mods con [packwiz](https://packwiz.infra.link/) (`packwiz modrinth add`, `packwiz curseforge add`).
2. Sube la versión en `pack.toml` y corre `packwiz refresh`.
3. Corre `python3 tools/cliente-json.py` y sube los cambios.

La versión de cada mod debe ser la misma que en el servidor. Los mods solo del servidor (spark, AI-Improvements, Create Track Map, Immersive Optimization) no van aquí.

Hecho a partir de [supercreate-pack](https://github.com/Jose-5011/supercreate-pack).
