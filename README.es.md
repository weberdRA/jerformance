# Jerformance

**Mantén tu ordenador ágil mientras trabajan los agentes de IA.**

Creado por Erdem Koçak, Weberd Agency, [weberd.net](https://weberd.net)

[English](README.md) · [Türkçe](README.tr.md) · [Français](README.fr.md) · Español · [中文](README.zh.md)

Estás trabajando en Photoshop. Dos agentes de programación inician a la vez una compilación y una prueba de navegador, y el ordenador deja de responder. Jerformance pone los comandos pesados de todos tus agentes en una sola cola y los inicia cuando el equipo tiene capacidad. Los comandos ligeros, como `git status`, no esperan.

## Instalación

Windows, en PowerShell:

```powershell
irm https://raw.githubusercontent.com/weberdRA/jerformance/v0.1.0-beta.1/install.ps1 | iex
```

macOS y Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/weberdRA/jerformance/v0.1.0-beta.1/install.sh | sh
```

El script descarga el programa de la página de versiones de este repositorio, comprueba su suma SHA-256 y configura las herramientas que encuentra. También añade un skill `jerformance` para Claude Code, Codex y Gemini CLI. No hacen falta permisos de administrador. El programa aún no está firmado, así que Windows puede mostrar una advertencia.

Después reinicia las sesiones abiertas. **Codex pide aprobar los hooks nuevos:** escribe `/hooks` una vez en Codex.

## Uso

Todo es automático. Si quieres mirar:

```text
jerformance status        carga y capacidad
jerformance queue         trabajos activos y en espera, con el motivo
jerformance profile eco   menos trabajo en paralelo (balanced, performance)
jerformance doctor        comprobar la instalación
jerformance run -- npm run build
jerformance uninstall --all --purge
```

Si no se encuentra el comando, usa `~/.jerformance/bin/jerformance`.

## Conviene saber

- Claude Code se confirmó en una sesión real en Windows. **Las demás herramientas solo se probaron con eventos de ejemplo.**
- Jerformance no detiene programas en marcha, no toca los ventiladores, la BIOS ni los ajustes de energía, y no aprueba ninguna solicitud de permiso.
- No controla el trabajo en la nube y no puede prometer que un ordenador nunca se bloquee.
- Cuesta tiempo: en nuestra medición limitada por el procesador, seis trabajos pesados tardaron el doble en total, mientras que el peor retraso de una tarea pequeña en primer plano bajó de 2067 ms a 4 ms (un solo portátil). Consulta [docs/benchmarks.md](docs/benchmarks.md).
- Sin telemetría. Los comandos y el código nunca se escriben en el disco.

Tabla de herramientas: [docs/compatibility.md](docs/compatibility.md). Documentación completa: [README en inglés](README.md). Licencia: [MIT](LICENSE).
