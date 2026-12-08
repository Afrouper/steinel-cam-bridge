# Bridge für Steinel CAM Leuchten auf ONVIF (RTSP), 2-Way Audio & Home Assistant

[![Latest Release](https://img.shields.io/github/v/release/Afrouper/steinel-cam-bridge?logo=github)](https://github.com/Afrouper/steinel-cam-bridge/releases)
[![CI Test & Build](https://github.com/Afrouper/steinel-cam-bridge/actions/workflows/ci.yml/badge.svg)](https://github.com/Afrouper/steinel-cam-bridge/actions/workflows/ci.yml)
[![CodeQL Analysis](https://github.com/Afrouper/steinel-cam-bridge/actions/workflows/codeql.yml/badge.svg)](https://github.com/Afrouper/steinel-cam-bridge/actions/workflows/codeql.yml)
[![golangci-lint](https://img.shields.io/badge/golangci--lint-passing-brightgreen?logo=go)](https://golangci-lint.run/)
[![Go Reference](https://pkg.go.dev/badge/github.com/Afrouper/steinel-cam-bridge.svg)](https://pkg.go.dev/github.com/Afrouper/steinel-cam-bridge)
[![Home Assistant Add-on](https://img.shields.io/badge/Home%20Assistant-Add--on-41BDF5?logo=home-assistant&logoColor=white)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2FAfrouper%2Fsteinel-cam-bridge)
[![Docker Image](https://img.shields.io/badge/Docker-GHCR-blue?logo=docker)](https://github.com/Afrouper/steinel-cam-bridge/pkgs/container/steinel-cam-bridge)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go)](https://go.dev)

Die Bridge ist eine hochperformanter, 100 % autarker **Go-Daemon** der in Docker (Compose) oder als HomeAssistant App betrieben
werden kann.
Sie verwandelt **Steinel CAM Außenleuchten** (**L 625 CAM SC**, **L 620 CAM**, **XLED CAM 1/2**, **Spot CAM**) in standardkonforme
**ONVIF Profile S/T/G Kamera** mit **RTSP-Streaming**, **2-Wege-Audio (Gegensprechen)**, **lokalem MicroSD-Speicherabruf** und
vollständiger **MQTT Home Assistant Auto-Discovery**.
Damit ist eine nahtlosen Integration in **Home Assistant**, **Synology Surveillance Station**, **Scrypted**, **Frigate** und weitere
möglich.
Mit Hilfe von Scrypted ist dann z.B. eine Integration in **Apple HomeKit Secure Video (HKSV)** möglich.

Da ich nicht alle Modelle selbst besitze kann ich nicht alles selbst direkt vertesten. Über Rückmeldungen würde ich mich freuen.

> [!WARNING]
> Trotz sorgfältiger Entwicklung und Verwendung der Schnittstellen der offiziellen (Nabto) SDKs und APIs die von der Kamera
bereitgestellt werden kann nicht garantiert werden das es zu keinen Komplikationen mit der Hardware der Kamera/Leuchte kommt.
Das Projekt oder meine Personen übernehmen keine Gewährleistung oder Sachmängelhaftung für eventuell eintretende Schäden
an der Hardware.

---

## ✨ Features & Home Assistant Integration

- **Standardisierter ONVIF Profile S, T & G Server**:
  - **Profile G (Edge Storage)**: Bereitstellung standardisierter Search-, Replay- und Recording-Dienste zur Wiedergabe und
    Synchronisation von MicroSD-Aufnahmen in NVRs (z. B. Synology Surveillance Station).
  - **WS-Discovery (UDP 3702)**: Automatische Erkennung im lokalen Netzwerk.
  - **Native Live-Snapshots**: NVRs und Clients (z. B. Scrypted Prebuffer, Home Assistant) erhalten hochauflösende Live-Standbilder direkt aus dem H.264-/H.265-Keyframe-Stream ohne Dummy-Platzhalter.

- **🔊 Volles 2-Way Audio (Gegensprechen) & Natives AAC-Audio**:
  - **Natives AAC-Audio (Standard)**: Automatisches Realtime-Transcoding des Kamera-Mikrofons (G.711u 8 kHz $\rightarrow$ AAC-LC 16 kHz).
    Keine extra Konfiguration für Transcoding des Audiosignals erforderlich.
  - **RTSP Audio Backchannel**: Durchleitung von HomeKit/Scrypted-Sprachdaten direkt an den Lautsprecher der Steinel-Leuchte
    (PCMU / G.711u 8000 Hz).

- **📹 Verbesserter Steinel L 620 CAM Support (Natives Sofia Video-Streaming)**:
  - **Direktes H.264/H.265-Streaming über Port 34567**: Empfängt den Videostrom direkt über das native Xiongmai Sofia/NetIP-Protokoll (`OPMonitor`). Die Bridge fordert beim Verbinden nach Möglichkeit H.264 an, erkennt aber automatisch am I-Frame (und im RTSP-Fallback am SDP), wenn eine Kamera oder Firmware trotzdem H.265 (HEVC) liefert, und schaltet RTSP-Ausgang und ONVIF-Profile passend um.
  - **Kein RTSP-Port 554 erforderlich**: Vollständig unabhängig vom internen RTSP-Port der Kamera. Funktioniert zuverlässig mit allen Firmware-Versionen (inkl. 2019er `V4.03.R12`), bei denen Port 554 werksseitig geschlossen ist.
  - **On-Demand-Streaming**: Das Video-Streaming von der Kamera startet nur bei aktiven RTSP-/ONVIF-Zuschauern und pausiert nach 15 Sekunden Leerlauf automatisch (`OPMonitor Stop`, 0 Pakete/s). Lichtsteuerung, Dämmerungssensor und PIR-Telemetrie bleiben durchgehend 24/7 aktiv.
  - **Zwei-Wege-Audio (Gegensprechen)**: Automatische Audio-Transkodierung von PCMU (µ-law) zu PCMA (A-law) für den internen Lautsprecher der L 620 sowie dynamische Audio-Aushandlung (`MsgTalkClaimV2Req`).
  - **Robuste Authentifizierung**: Zuverlässiger Login via Challenge-Response MD5 sowie adaptiver RSA-PKCS#1-v1.5-Verschlüsselung (`DVRIP-Xm030`) mit 100 % Passwort-Maskierung (CWE-312).

- **🏠 Home Assistant MQTT Auto-Discovery (Strukturierte Gerätesteuerung)**:
  - **🎮 Steuerung**:
    - **Flutlicht (`light.light`)**: Scheinwerfer an-/ausschalten und Helligkeit stufenlos dimmen.
    - **Betriebsmodus (`select.mode`)**: Umschalten zwischen `Sensor (Automatik)`, `Dauerlicht` und `Aus`.
    - **Alarmsirene (`siren.siren`)**: Sofortiges Auslösen und Stoppen des akustischen Alarms der Außenleuchte mit
      Live-Zustandsrückmeldung (`ON` / `OFF`).
  - **🎬 Ereignisse & Aufnahmen**:
    - **Bewegung (`binary_sensor.motion`)**: Bewegungserkennung (PIR / Kamera-Bildanalyse oder automatischer Trigger bei neuen SD-Karten-Aufnahmen).
    - **Letzte SD-Aufnahme (`sensor.letzte_sd_aufnahme`)**: Persistente Entität (`retained: true`) für Dashboards mit aktuellem Zeitstempel und vollständigen Attributen (`thumbnail_url`, `video_url`, `duration_sec`, `file_size_bytes`).
    - **Letzte SD-Aufnahme Event (`event.letzte_sd_aufnahme_event`)**: Flüchtiger Event-Trigger (`retained: false`) für Automationen und Push-Mitteilungen ohne unerwünschte Geister-Benachrichtigungen bei Home-Assistant-Neustarts.
    - **Automatisches Thumbnail Self-Healing**: Fehlende Vorschaubilder bestehender Aufnahmen werden beim Start automatisch repariert.
  - **📊 Home Assistant Dashboard Beispiel (Lovelace Markdown-Karte)**:
    ```yaml
    type: markdown
    title: Letzte Aufnahme
    content: >
      {% set rec = states.sensor.steinel_cam_letzte_sd_aufnahme.attributes %}
      {% if rec.thumbnail_url %}
      ![Vorschau]({{ rec.thumbnail_url }})

      **Zeitpunkt:** {{ states('sensor.steinel_cam_letzte_sd_aufnahme') | as_timestamp | timestamp_custom('%d.%m.%Y %H:%M:%S') }}
      **Dauer:** {{ rec.duration_sec }}s | **Größe:** {{ (rec.file_size_bytes / 1024 / 1024) | round(1) }} MB

      [▶️ Video ansehen / herunterladen]({{ rec.video_url }})
      {% else %}
      Noch keine Aufnahme im Cache.
      {% endif %}
    ```
  - **⚙️ Konfiguration (Einstellungsbereich)**:
    - **Dämmerungsschwelle (`number.lux_threshold`)**: Schaltschwelle in Lux (`2`–`2000 lx`), ab welcher Umgebungsdunkelheit das Licht bei Bewegung schaltet.
    - **Hauptlicht Helligkeit (`number.highlight`)**: Maximale Leuchtstärke des Flutlichts (`10`–`100 %`).
    - **Grundlicht Helligkeit (`number.lowlight`)**: Dauerhafte Nachtlicht-Helligkeit (`0`–`50 %`).
    - **Grundlicht Dauer (`number.lowlight_duration`)**: Leuchtdauer des Grundlichts (`0`–`12 h`, modellübergreifend harmonisiert).
    - **Grundlicht (`switch.lowlight_switch`)**: Ein/Aus wie der Schalter in der STEINEL CAM App (aus = `0 %`, ein = zuletzt eingestellte Helligkeit).
    - **Nachlaufzeit (`number.duration`)**: Einschaltdauer des Hauptlichts nach Bewegung (`5`–`900 s`).
    - **PIR-Empfindlichkeit (`number.pir_sensitivity`)**: Reichweite / Sensitivität des Bewegungsmelders (`0`–`100 %`).
    - **Videoauflösung (`select.resolution`)**: Live-Umschaltung der Kameraauflösung (`1080p`, `720p`, `360p`).
    - **Kamera-Einstellungen (L 625 & L 620 / XLED CAM 1)**:
      - **Zeitstempel im Bild (`switch.osd_switch`)** und **Zeitstempel Position (`select.osd_position`)**: Einblendung aus oder in einer der vier Ecken.
      - **Lautsprecher Lautstärke (`number.volume`)**: `0`–`100 %`.
      - **Kamera-Erkennung (`select.detect_mode`)**: `KI-Erkennung` / Bewegungserkennung oder `Aus` (ohne Erkennung schreibt die Kamera keine SD-Aufnahmen).
      - **SD-Aufnahme (`select.record_mode`)**: `Keine Aufnahme`, `Bewegung durch Kamera`, `Kamera oder Bewegungsmelder`.
      - **Zusätzlich nur L 625**: **Erkennungsrahmen (`switch.draw_frame`)**, **Personenerkennung (`select.ai_person`)** (`Niedrig`, `Mittel`, `Hoch`), **Licht bei Bildänderung (`switch.pixel_change`)**.
  - **🩺 Diagnose & Aktionen**:
    - **PIR-Status (`binary_sensor.pir_status`)**: Zeigt den Betriebszustand des PIR-Sensors an (`running`).
    - **Kamera-Diagnose**: SD-Karte frei / belegt / Größe (`sensor.sd_free`, `sensor.sd_used`, `sensor.sd_total`, GB), SD-Karte Status (`sensor.sd_status`) und Firmware (`sensor.firmware`) für L 625 & L 620 / XLED CAM 1; zusätzlich WLAN-Signal (`sensor.wifi_signal`, %) bei L 625.
    - **Kamera-Firmware / Leuchten-Firmware (`update.firmware_update`, `update.mcu_update`)**: Zeigen installierte und von der Kamera gemeldete Version; die Installation ist nur möglich, wenn die Kamera selbst ein Update anbietet.
    - **Kamera neu starten (`button.reboot`)**: Kontrollierter Neustart des Kamera-SoC.
    - **Kamera-Session neu aufbauen (`button.reconnect`)**: Manueller Reconnect und Neuinitialisierung der Kamera-Verbindung.

- **💡 Hinweise zu Hardware-Grenzen & Bewegungserkennung**:
  - **Kein kontinuierlicher Luxmeter-Sensor (`sensor.lux`)**: Die Steinel-Kamera besitzt keinen digitalen Helligkeitsmesser
    (wie eine Wetterstation), sondern einen analogen Photowiderstand (LDR), der lediglich mit der eingestellten Dämmerungsschwelle
    abgeglichen wird.
  - **Kein lokaler Hardware-PIR-Push (`binary_sensor.motion`)**: Die Kamera-Firmware meldet Bewegungsevents ab Werk
    ausschließlich über das Cloud-Gateway des Herstellers an die Steinel-Smartphone-App. Auf der lokalen Schnittstelle wird der
    1080p-Live-Stream bereitgestellt.
  - **Bewegungserkennung & Apple HomeKit Secure Video (HKSV)**: Die Bewegungserkennung wird in Smart-Home-Umgebungen
    standardmäßig per Video-Bildanalyse realisiert:
    - **In Home Assistant**: Über **Frigate** oder **MotionEye** für präzise KI-Objekterkennung (Personen, Fahrzeuge, Tiere).
    - **In Scrypted**: Über das offizielle Plugin **`OpenCV Motion Detector`** (`@scrypted/opencv`) für latenzfreie
      HomeKit-Mitteilungen und HKSV-Cloud-Aufzeichnungen.

- **Autarkes Single-Binary**: Kein Python, kein Node.js und kein separater MediaMTX-Server erforderlich.
  - Im Betrieb als HomeAssistant AddOn Image mit minimalsten Abhängigkeiten.
- **Mehrkamera-Betrieb (Multi-Camera Support)**:
  - Gleichzeitiger Betrieb mehrerer Kameras über eine einzige Bridge-Instanz ohne zusätzliche Server-Ports.
  - RTSP-Streaming über getrennte URL-Pfade (z. B. `rtsp://<host>:8554/steinel-einfahrt`, `rtsp://<host>:8554/steinel-garten`).
  - ONVIF Profile S/T/G mit getrennten Video-Sources und Channels für NVR-Systeme (z. B. Synology Surveillance Station, Scrypted).
  - MQTT Auto-Discovery mit individuellen Gerätenamen (`Steinel Einfahrt`, `Steinel Garten`) unter kollisionsfreien Topics (`steinel/<DeviceID>/...`).
  - 100 % abwärtskompatibel zu bestehenden Einzelkamera-Konfigurationen.
- **24/7 Resilienz & Watchdog**: RTP-Silence Watchdog, 30s Cooldown, mDNS-Wakeup.

---

## 🐳 Bereitstellung (Home Assistant Add-on & Docker)

### Option A: Home Assistant Add-on (Empfohlen für Home Assistant Nutzer)

[![Open your Home Assistant instance and show the add-on store with a specific repository enabled.](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2FAfrouper%2Fsteinel-cam-bridge)

1. Klicken Sie auf das **"Open in Home Assistant" Badge** oben oder fügen Sie in Home Assistant unter **Einstellungen ➔ Add-ons ➔ Add-on Store ➔ Repositories** (Drei-Punkte-Menü) folgende URL hinzu:
   ```text
   https://github.com/Afrouper/steinel-cam-bridge
   ```
2. Wählen Sie **"Steinel CAM Bridge"** aus und klicken Sie auf **Installieren**.
3. Tragen Sie im Reiter **Konfiguration** Ihre `camera_ip` und den `qr_code` ein und klicken Sie auf **Starten**!

---

### Option B: Standalone Docker Compose (Empfohlen für Server / NAS mit Security Hardening)

Eine fertige Vorlage für Docker Compose inkl. Multi-Kamera-Konfigurationsdatei finden Sie unter [`examples/docker-compose.yml`](examples/docker-compose.yml) und [`examples/config.json`](examples/config.json).

1. Vorlage und Beispiel-Konfiguration anpassen (z. B. IP-Adressen und Zugangsdaten für Haustür und Garten eintragen).
2. Starten mit:
   ```bash
   docker compose up -d
   ```

### Option C: Standalone Docker Run (Gehärtet)

```bash
docker run -d \
  --name steinel-cam-bridge \
  --restart unless-stopped \
  --net=host \
  --user "1000:1000" \
  --security-opt no-new-privileges:true \
  --cap-drop ALL \
  --cap-add NET_BIND_SERVICE \
  --read-only \
  --tmpfs /tmp:rw,noexec,nosuid,size=64M \
  --memory=256m \
  --cpus=0.5 \
  --pids-limit=100 \
  -e CAMERA_IP="IP-ADDESS" \
  -e QR_CODE="did=de-xxxxxxx,pid=pr-xxxxx,sct=xxxx,pairPwd=xxxx" \
  -e AUDIO_CODEC="aac" \
  -e MQTT_BROKER="tcp://<IP-ADDESS>:1883" \
  -e MQTT_USER="homeassistant" \
  -e MQTT_PASSWORD="secretpassword" \
  -v ./data:/data \
  ghcr.io/afrouper/steinel-cam-bridge:latest
```

---

## 📱 Einbindung in Home Assistant & Scrypted

### 1. Home Assistant (MQTT)
Wird kein separater MQTT Broker konfiguriert wird automatisch der in HomeAssistant integrierte
[Standard Broker](https://github.com/home-assistant/addons/tree/master/mosquitto) verwendet. In Home Assistant unter
**Einstellungen ➔ Geräte & Dienste ➔ MQTT** erscheint automatisch das Gerät **"Steinel L 625 CAM SC"** mit allen Licht-,
Sensor- und Steuerungsentitäten:

<p align="center">
  <img src="docs/HomeAssistant%20Controles.png" alt="Home Assistant Steuerung und Sensoren" width="400">
</p>

### 2. Scrypted (Home Assistant Add-on oder Standalone)
Egal ob Scrypted als **Home Assistant Add-on** oder als eigenständige Instanz läuft:
1. Im Scrypted **ONVIF Plugin** auf *Add Camera* klicken (IP-Adresse des Bridge-Servers, Port `8000`).
2. Scrypted erkennt automatisch **1080p Video, natives AAC-Mikrofon und Gegensprechanlage**.
3. **Natives Audio**: Die Bridge liefert standardmäßig natives **AAC-Audio (16 kHz)**. In Scrypted ist **kein manuelles Audio-Transcoding im HomeKit-DEBUG-Reiter erforderlich**.
4. **Bewegungserkennung für HKSV aktivieren**:
   - In Scrypted unter **Plugins** das Plugin **`OpenCV Motion Detector`** (`@scrypted/opencv`) installieren.
   - Auf der Steinel-Kamera im Reiter **Extensions** das Plugin **OpenCV Motion Detector** aktivieren.
5. Im **HomeKit Plugin** die Kamera aktivieren ➔ Live-Streaming & HKSV-Aufnahmen in Apple Home laufen vollautomatisch!

<p align="center">
  <img src="docs/Scrypted%20Kamera.png" alt="Scrypted ONVIF Kamera Integration" width="800">
</p>

---

## 🗄️ SD-Karten REST API & Lokaler Aufnahme-Cache (Ereignisse, Snapshots & Video-Download)

Die Bridge stellt auf Port `8000` eine direkte 1:1 REST-API bereit, um Aufnahmen der internen SD-Karte abzufragen, per HTTP-Stream herunterzuladen oder direkt aus dem lokalen Cache der Bridge abzuspielen:

| Endpunkt | Methode | Beschreibung |
|---|---|---|
| `/api/sdcard/events` | `GET` | Liefert die JSON-Liste aller Video-Ereignisse (Query-Parameter: `start`, `end`, `page`, `limit`). Standardmäßig direkt aus dem schnellen lokalen Cache! |
| `/api/sdcard/events/{id}/thumbnail.jpg` | `GET` | Liefert das extrahierte JPEG-Vorschaubild (5s-Keyframe) der Aufnahme direkt aus dem lokalen Speicher (ideal für Home Assistant Push-Benachrichtigungen) |
| `/api/sdcard/events/{id}/video.mp4` | `GET` | Streamt die MP4-Aufnahme (2560x1440 HEVC / AAC). Bei gecachten Dateien mit vollem HTTP 206 Range-Support für sofortiges Vor- und Zurückspulen |

> [!TIP]
> **Lokaler Aufnahme-Cache & automatisches Housekeeping**:
> Die Bridge hält standardmäßig die **letzten 5 Aufnahmen** (`CACHE_RECORDINGS=5`, ca. 40–75 MB) im lokalen Speicher vor (`/data/recordings`). Bei Erkennung einer neuen Aufnahme wird der Clip automatisch im Hintergrund heruntergeladen und ein 5-Sekunden-Snapshot generiert. Ältere Aufnahmen werden per automatischem Housekeeping (FIFO) bereinigt. Anfragen werden ohne Belastung der Kamera-CPU mit 0 ms Latenz beantwortet.

> [!NOTE]
> **Eingebauter Hardware-Schutz (Concurrency = 1)**: Um die kleine Embedded-CPU der Steinel-Kamera vor Überlastung zu schützen, erlaubt die Bridge beim Zugriff auf die Kamera immer nur **genau einen aktiven Transfer gleichzeitig**. Gecachte Aufnahmen und Snapshots werden hingegen ohne Kamera-Beteiligung parallel direkt von der Festplatte ausgeliefert.

---

## 💻 Lokale Entwicklung (macOS & Linux)

Die Bridge kann vollständig nativ auf einem Entwickler-Rechner (macOS / Linux) ohne Docker gebaut, getestet und ausgeführt werden:

### 1. Nabto SDK vorbereiten
Laden Sie die passende native Nabto Client SDK-Bibliothek (`libnabto_client.dylib` bzw. `.so`) einmalig in das lokale `.sdk/`-Verzeichnis herunter:
```bash
./scripts/setup-sdk.sh
```

### 2. Lokale Tests ausführen
```bash
# macOS:
DYLD_LIBRARY_PATH="$(pwd)/.sdk/lib" go test -v ./...

# Linux:
LD_LIBRARY_PATH="$(pwd)/.sdk/lib" go test -v ./...
```

### 3. Natives Binary kompilieren
```bash
# macOS:
CGO_LDFLAGS="-L$(pwd)/.sdk/lib -lnabto_client" CGO_CFLAGS="-I$(pwd)/.sdk/include" go build -o steinel-bridge ./cmd/steinel-bridge

# Linux:
CGO_LDFLAGS="-L$(pwd)/.sdk/lib -lnabto_client" CGO_CFLAGS="-I$(pwd)/.sdk/include" go build -o steinel-bridge ./cmd/steinel-bridge
```

### 4. Bridge lokal starten
```bash
# macOS (Steinel L 625 CAM SC via Nabto Edge CGo):
DYLD_LIBRARY_PATH="$(pwd)/.sdk/lib" ./steinel-bridge \
  -ip 192.168.1.100 \
  -qr "did=de-xxxxxxx,pid=pr-xxxxx,sct=xxxx,pairPwd=xxxx" \
  -key ./data/local_client.key \
  -log-level debug

# Linux (Steinel L 625 CAM SC via Nabto Edge CGo):
LD_LIBRARY_PATH="$(pwd)/.sdk/lib" ./steinel-bridge \
  -ip 192.168.1.100 \
  -qr "did=de-xxxxxxx,pid=pr-xxxxx,sct=xxxx,pairPwd=xxxx" \
  -key ./data/local_client.key \
  -log-level debug

# Steinel L 620 CAM / XLED CAM 1 (kein CGo / Nabto SDK erforderlich):
./steinel-bridge \
  -ip 192.168.1.100 \
  -type l620 \
  -user admin \
  -pass "meinpasswort" \
  -log-level debug
```

---

## ⚙️ Konfiguration & Umgebungsvariablen

Die Konfiguration erfolgt nach den Grundsätzen einer [12-Factor App](https://12factor.net/config) in folgender Prioritätsreihenfolge:
1. **Explizite CLI-Flags** (höchste Priorität)
2. **Umgebungsvariablen**
3. **Konfigurationsdatei** (`/data/options.json` im Home Assistant Add-on)
4. **Interne Defaults**

### Kameraverbindung & Authentifizierung

| Umgebungsvariable | CLI-Flag | Standard | Beschreibung |
|---|---|---|---|
| `CAMERA_IP` | `-ip` | `""` | Lokale IP-Adresse der Steinel-Kamera im Heimnetz *(Pflicht)* |
| `CAMERA_TYPE` | `-type` | `auto` | Kameramodell: `auto` (automatische Erkennung), `l625` (L 625 CAM SC), `l620` (L 620 CAM / XLED CAM 1) |
| `CAMERA_USER` | `-user` | `admin` | Benutzername für L 620 CAM (Standard: `admin`) |
| `CAMERA_PASSWORD` / `CAMERA_PASS` | `-pass` *(oder `-password`)* | `""` | Geräte-Passwort für L 620 CAM (in der Steinel-App vergeben) |
| `BRIDGE_USER` | `-bridge-user` | `""` | Optionaler Benutzername für den Zugangsschutz der Bridge (RTSP, ONVIF, REST). Leer = offener Zugriff |
| `BRIDGE_PASS` / `BRIDGE_PASSWORD` | `-bridge-pass` *(oder `-bridge-password`)* | `""` | Optionales Passwort für den Zugangsschutz der Bridge (RTSP Digest/Basic, ONVIF HTTP Digest / WS-Security, REST API) |
| `BRIDGE_MAC` | `-mac` | `00:0C:43:00:01:02` | Eindeutige virtuelle MAC-Adresse der Bridge für ONVIF NVRs (Standard: `00:0C:43:00:01:02`) |
| `CONFIG_PATH` | `-config` | `""` | Pfad zu einer JSON-Konfigurationsdatei (z. B. für Mehrkamera-Setups) |
| `QR_CODE` | `-qr` | `""` | QR-Code Payload aus der Steinel App ("Kamera teilen") für automatisches Pairing der L 625 CAM SC |
| `KEY_PATH` | `-key` | `data/client.key` | Speicherpfad für den persistenten ECC-Schlüssel (L 625 CAM SC) |
| `RESET_PAIRING` | `-reset-pairing` | `false` | Löscht den gespeicherten Private Key und erzwingt ein erneutes Pairing mit dem angegebenen QR-Code |

### Streaming & Server-Ports

| Umgebungsvariable | CLI-Flag | Standard | Beschreibung |
|---|---|---|---|
| `RESOLUTION` | `-res` | `1080p` | Videoauflösung: `1080p`, `720p`, `360p` |
| `AUDIO_CODEC` | `-audio-codec` | `aac` | Audio-Codec des RTSP/ONVIF Streams: `aac` (nativ transkodiert, empfohlen), `pcmu` (Raw Passthrough) oder `none` (reiner Videostream ohne Mikrofon und Gegensprechen) |
| `HOLD_LAST_FRAME_SECONDS` | – | `300` | L 625: Liefert die Kamera kein Video, wird das letzte Keyframe so viele Sekunden lang einmal pro Sekunde wiederholt, damit RTSP-Clients verbunden bleiben. `0` schaltet das ab |
| `DEVICE_INFO_INTERVAL_MINUTES` | – | `0` | L 625: Wiederholt `get_device_info` (WLAN-Signal, SD-Karte, Firmware, Update-Angebot) in diesem Abstand. `0` = nur beim Verbinden. Die Kamera friert nach rund 328 dieser Abfragen seit ihrem letzten Neustart ein, daher große Abstände wählen |
| `INSTANT_START` | – | `false` | Neue RTSP-Clients erhalten sofort die laufende GOP statt auf das nächste Keyframe zu warten. Standard aus: Der Client bekommt bis zu 2 s Video auf einmal, was auf WLAN-Tablets den flüssigen Start verzögert hat |
| `RTSP_PORT` | `-port` | `8554` | Port des integrierten RTSP-Servers |
| `DEBUG_API` | – | `false` | L 625: Schaltet `POST /api/debug/command` frei, über das einzelne JSON-Befehle direkt an die Kamera gehen (bei mehreren Kameras mit `?camera=<path>`, sonst die erste). Nur zur Firmware-Analyse einschalten; ohne Bridge-Zugangsschutz ist der Endpunkt im LAN offen, die Bridge warnt dann beim Start |
| `RTSP_PATH` | `-path` | `steinel` | Stream-Pfad des RTSP-Servers (`rtsp://<host>:<port>/<path>`) |
| `ONVIF_PORT` | `-onvif` | `8000` | Port des integrierten ONVIF HTTP- und SD-Karten REST API-Servers |

### Speicherung & MicroSD-Synchronisation

| Umgebungsvariable | CLI-Flag | Standard | Beschreibung |
|---|---|---|---|
| `SDCARD_SYNC_INTERVAL` / `SYNC_INTERVAL` | `-sync-interval` *(oder `-sdcard-sync-interval`)* | `120` | Intervall in Sekunden für die Hintergrundabfrage neuer MicroSD-Aufnahmen (0–300 s, `0` = zyklisches Polling deaktiviert) |
| `SDCARD_DOWNLOAD_RATE_LIMIT_KBPS` | `-sdcard-rate-limit` | `400` | Rate-Limit in KB/s für Hintergrund-Downloads von der SD-Karte (schützt SoC und Live-Stream; 0 = ungedrosselt) |
| `SDCARD_RECOVERY_TIMEOUT_MINUTES` | — | `45` | Timeout in Minuten zur automatischen Reinitialisierung bei hängenden SD-Karten-Downloads |
| `CACHE_RECORDINGS` | `-cache-recordings` | `5` | Anzahl der lokal vorgehaltenen Aufnahmen (MP4-Videos und JPG-Thumbnails) |
| `CACHE_DIR` | `-cache-dir` | `/data/recordings` | Lokaler Speicherpfad für zwischengespeicherte Videoaufnahmen und Vorschaubilder |

### Nabto Edge Treiber & Diagnose (L 625 CAM SC)

| Umgebungsvariable | CLI-Flag | Standard | Beschreibung |
|---|---|---|---|
| `NABTO_DRIVER` | `-nabto-driver` | `cgo` | Nabto-Treiber-Engine: `cgo` (offizielles C-SDK, empfohlen & Standard) oder `pure` (nativer Go-Stack, experimentell) |
| `USE_CGO_NABTO` | `-use-cgo` | `true` | Boolean-Schalter für CGo-Treiber (`true` = cgo, `false` = pure) |
| `LOG_LEVEL` | `-log-level` | `info` | Log-Level zur System- und Fehleranalyse: `error`, `warning` / `warn`, `info` (Standard), `debug` (ausführlich), `trace` (inkl. Steuersignale & Pakete) |
| `LOG_FORMAT` | — | `console` | Ausgabeformat der Logs: `console` (menschenlesbar mit Timestamps) oder `json` (strukturiertes JSON) |
| `IS_BETA` / `BETA` | `-beta` | `false` | Kennzeichnet die Instanz bei der IAM-Registrierung auf der Kamera als Beta (`steinel-bridge-beta-...`) |

#### Nabto Treiber-Vergleich: CGo vs. Pure Go (`nabto_driver`)

Die Bridge bietet für die **Steinel L 625 CAM SC** zwei austauschbare Nabto Edge Treiber-Implementierungen. Sämtliche übergeordneten Features (WebRTC-Streaming, Zwei-Wege-Audio, SD-Karten-Aufnahmen, MQTT, Home Assistant Sensoren, Exponential Backoff und Watchdogs) funktionieren **zu 100 % identisch und unabhängig** von der Treiber-Wahl:

| Kriterium | CGo Treiber (`nabto_driver: cgo`) *(Standard)* | Pure Go Treiber (`nabto_driver: pure`) *(Experimentell)* |
| :--- | :--- | :--- |
| **Technologie** | Offizielle C-Bibliothek (`libnabto_client.so`) von Nabto ApS über CGo | 100 % nativer Go-Code (Pion DTLS 1.2 + Custom Stream Framer) |
| **Abhängigkeiten** | Lädt beim 1. Start die native C-Library automatisch nach | **Null externe C-Abhängigkeiten** (reines Go Single Binary) |
| **Kamera-Findung** | Unterstützt mDNS-Broadcasts und automatische Erkennung | Benötigt zwingend die Angabe der festen lokalen IP (`camera_ip`) |
| **Verbindungsaufbau** | Extrem fehlertolerant durch jahrelang gereifte C-State-Machine | Funktioniert stabil; bei abruptem Stromverlust der Kamera evtl. 1 Reconnect-Zyklus mehr |
| **Ressourcen** | Minimaler CGo-Overhead beim Context-Switching | Sehr speichereffizient dank eigenem `sync.Pool` Buffer-Pooling |

> [!TIP]
> **Empfehlung**: Für den produktiven Einsatz im Home Assistant Add-on ist **`nabto_driver: cgo`** als Standardeinstellung die beste Wahl (*„Set and forget“*). Der **`pure`**-Treiber ist ideal für schlanke Container-Umgebungen, Architekturen ohne C-Toolchain oder als zukunftssichere, vollständig quelloffene Alternative.

### MQTT & Home Assistant Integration

| Umgebungsvariable | CLI-Flag | Standard | Beschreibung |
|---|---|---|---|
| `MQTT_BROKER` | `-mqtt-broker` | `""` | MQTT Broker URL (z. B. `tcp://192.168.1.100:1883`). Leer lassen für automatische Supervisor-Erkennung im Home Assistant Add-on |
| `MQTT_USER` | `-mqtt-user` | `""` | MQTT Benutzername |
| `MQTT_PASSWORD` | `-mqtt-pass` | `""` | MQTT Passwort |
| `MQTT_TOPIC_PREFIX` | `-mqtt-topic` | `steinel` | MQTT Basis-Topic (Geräte-ID wird automatisch angehängt: `<prefix>/<did>/...`) |
| `MQTT_DISCOVERY_PREFIX` | `-mqtt-disc` | `homeassistant` | Home Assistant MQTT Auto-Discovery Prefix |

### 📸 Mehrkamera-Konfiguration (Multi-Camera)

Über das Home Assistant Add-on (Konfigurationsreiter) oder eine externe Konfigurationsdatei (z. B. `-config config.json` bzw. `/data/options.json` im Docker-Container) können beliebig viele Kameras parallel über dieselbe Instanz betrieben werden, ohne zusätzliche Netzwerkports öffnen zu müssen:

#### 1. Konfiguration im Home Assistant Add-on (YAML-Modus)

Unter **Einstellungen ➔ Add-ons ➔ Steinel CAM Bridge ➔ Konfiguration** (Drei-Punkte-Menü ➔ *Als YAML bearbeiten*):

```yaml
cameras:
  - name: "Haustür"
    camera_ip: "192.168.1.100"
    qr_code: "did=de-xxxxxxx,pid=pr-xxxxx,sct=xxxx,pairPwd=xxxx"
    rtsp_path: "steinel-haustuer"
  - name: "Garten"
    camera_ip: "192.168.1.101"
    camera_type: "l620"
    camera_password: "geheimes_passwort"
    rtsp_path: "steinel-garten"
mqtt_broker: "tcp://192.168.1.50:1883"
log_level: "info"
```

#### 2. Standalone Docker / JSON-Konfiguration

```json
{
  "cameras": [
    {
      "name": "Haustür",
      "camera_ip": "192.168.1.100",
      "qr_code": "did=de-xxxxxxx,pid=pr-xxxxx,sct=xxxx,pairPwd=xxxx",
      "rtsp_path": "steinel-haustuer"
    },
    {
      "name": "Garten",
      "camera_ip": "192.168.1.101",
      "camera_type": "l620",
      "camera_password": "geheimes_passwort",
      "rtsp_path": "steinel-garten"
    }
  ],
  "mqtt_broker": "tcp://192.168.1.50:1883"
}
```

#### Unterstützte Optionen pro Kamera (`cameras: [...]`)

| Parameter | Typ | Pflicht | Beschreibung |
|---|---|---|---|
| `name` | String | Ja | Eindeutiger Anzeigename der Kamera (z. B. `Einfahrt`, `Garten`). Bildet das MQTT-Gerät `Steinel <Name>` |
| `camera_ip` | String | Ja | Lokale IP-Adresse der Kamera im Heimnetz |
| `camera_type` | String | Nein | Modell: `auto` (Standard, Port-Probe), `l625` (L 625 CAM SC / WebRTC) oder `l620` (L 620 CAM / Sofia) |
| `qr_code` | String | Nein | Pairing-String der Steinel App für L 625 CAM SC (`did=...,pid=...,sct=...,pairPwd=...`) |
| `camera_password` | String | Nein | Geräte-Passwort für L 620 CAM / XLED CAM 1 |
| `camera_user` | String | Nein | Benutzername für L 620 CAM (Standard: `admin`) |
| `camera_mac` | String | Nein | Optionale MAC-Adresse. Wird standardmäßig deterministisch abgeleitet (`00:0C:43:00:01:02`, `00:0C:43:00:01:03`, ...) |
| `rtsp_path` | String | Nein | Eigener RTSP-Pfad (Standard: normalisierter Name, z. B. `steinel-einfahrt`) |
| `resolution` | String | Nein | Standardauflösung: `1080p`, `720p`, `360p` |
| `audio_codec` | String | Nein | Audioformat: `aac` (Standard, transkodiert), `pcmu` oder `none` (kein Ton) |
| `nabto_driver` | String | Nein | Nabto-Engine für L 625: `cgo` (Standard) oder `pure` |
| `reset_pairing` | Bool | Nein | Erzwingt erneutes Pairing der L 625 beim Start |

#### Routing & Zugriff im Multi-Kamera-Modus

- **RTSP-Streaming (:8554)**: Jede Kamera wird unter ihrem konfigurierten Pfad bereitgestellt (z. B. `rtsp://<bridge-ip>:8554/steinel-haustuer` und `rtsp://<bridge-ip>:8554/steinel-garten`).
- **ONVIF Mehrkanal (:8000)**: Die Bridge exportiert für jede Kamera einen eigenen VideoSource-Kanal und eigene Profile (`Profile_steinel-haustuer_Main`, `Profile_steinel-garten_Main`). In NVRs (wie Synology Surveillance Station oder Scrypted) können alle Kanäle über dieselbe IP/Port-Kombination hinzugefügt werden.
- **REST-API & SD-Karten-Cache (:8000)**: Alle Kamera-Endpunkte stehen pfadbasiert unter `/api/cameras/<pfad>/...` (`status`, `light`, `debug/command`, `sdcard/events`, `sdcard/events/<id>/thumbnail.jpg`, `video.mp4`) sowie abwärtskompatibel über `?camera=<pfad>` bereit (z. B. `/api/sdcard/events?camera=steinel-garten`). MQTT-Aufnahme-Events (`thumbnail_url`, `video_url`) nutzen automatisch das pfadbasierte Format.
- **Home Assistant MQTT**: Jede Kamera wird automatisch als eigenständiges Gerät mit vollständigen Steuerungs-, Sensor- und Aufnahme-Entitäten registriert (`Steinel Haustür`, `Steinel Garten`) unter separaten Topics (`steinel/<DeviceID>/...`).

---

## 📄 Lizenz & Disclaimer

- **Projektlizenz:** Dieses Projekt ist unter der [MIT License](LICENSE) lizenziert.
- **Third-Party Lizenzen:** Siehe [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md) für Hinweise zum Nabto Edge Client SDK und zu den Go-Bibliotheken.

> [!NOTE]
> Das bereitgestellte Docker-Image enthält keinerlei proprietäre Fremdbibliotheken. Da die Nabto Lizenz keine Distribution zulässt, wird beim allerersten Start
> des Containers die benötigte `libnabto_client.so` vollautomatisch direkt von [Nabtos offiziellem GitHub-Repository](https://github.com/nabto/nabto-client-sdk-releases) auf das System des Nutzers geladen
> und persistent im Cache (`/data/lib/`) gespeichert.

> [!NOTE]
> Dies ist ein unabhängiges Open-Source-Community-Projekt. Es steht in keiner geschäftlichen Verbindung zur STEINEL GmbH, Nabto ApS oder Apple Inc. Alle Markennamen sind Eigentum der jeweiligen Rechteinhaber.
