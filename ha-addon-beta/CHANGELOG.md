# Changelog (Beta)

Alle wichtigen Änderungen für das **Steinel CAM Bridge Beta** Add-on werden hier dokumentiert.

## 1.6.0

> **Hinweis:** Stable-Release **1.6.0** — fasst alle Neuerungen der Betas (`1.6.0-beta.1` bis `1.6.0-beta.6`) zusammen.

### 🚀 Highlights & Neuerungen

- **Xiongmai L 620 / XLED CAM 1 (H.265, Recovery, OPTalk & Einstellungen)** (*@szoux*):
  - **H.265 (HEVC) End-to-End**: Automatische I-Frame-Erkennung, dynamische RTSP-/ONVIF-Umschaltung, `pkg/h265x`-Pipeline mit Sofortstart/GOP-Pufferung sowie HEVC- & Standard-AAC-Muxing für SD-Aufnahmen (`?audio=0` Opt-out).
  - **Stabilität & Steuerung**: Sofia-Stream-Recovery mit `OPMonitor Stop`, entkoppelter `controlDemux`-Hintergrund-Reader, isolierter RTSP-Rückkanal mit Zwei-Socket-`OPTalk`, synchronisierte MCU-Leuchtenbefehle und angebundene Home-Assistant-Einstellungen/Diagnosen.
- **L 625 CAM SC (Freeze-Schutz, Einstellungen & RTSP-Kontinuität)** (*@Grossmeister-T*):
  - **Freeze-Schutz**: `get_device_info` wird nur noch einmal pro Session abgefragt (`device_info_interval_minutes`, Standard: `0`).
  - **Stream-Kontinuität & Optionen**: Durchgehender RTSP-Stream über Session-Wechsel hinweg (`hold_last_frame_seconds`, `instant_start`), automatische Auflösungsprüfung und `audio_codec: none`.
  - **Home Assistant & Diagnose**: Neue Entitäten (Zeitstempel, Lautstärke, Erkennung, Erkennungsrahmen, Personenerkennung, SD-Aufnahme, Licht bei Bildänderung, WLAN/SD/Firmware-Sensoren, `switch.lowlight_switch`, Updates & Neustart) sowie optionaler Diagnose-Endpunkt `POST /api/debug/command` (`debug_api`).
- **Live-Snapshots, Multi-Kamera-API & Stabilitäts-Härtung** (*@Afrouper*):
  - Echte Live-Keyframe-Snapshots für ONVIF `SnapshotUri`, pfadbasierte Kamera-REST-Routen (`/api/cameras/<pfad>/...`) inkl. angepasster MQTT-URLs sowie umfassende Concurrency-, Deadlock- und Sicherheits-Härtung.
- **Abhängigkeiten** (*@dependabot[bot]*): Updates für `pion/dtls/v3`, `pion/webrtc/v4`, `paho.mqtt.golang` und `golang.org/x/time`.

### 🙏 Danke an alle Mitwirkenden

Vielen herzlichen Dank an **@szoux**, **@Grossmeister-T**, **@Afrouper** und **@dependabot[bot]** für die vielen Verbesserungen, Fixes und Tests in diesem Release!

## 1.6.0-beta.6

> **Hinweis:** Dieses Release fasst alle Neuerungen der Version 1.6.0 (Beta.1 bis Beta.6) zusammen.

### 🚀 Highlights & Neuerungen (v1.6.0)

#### 🆕 Neu in Beta.6
- **Pfad-basiertes Multi-Kamera-Routing für REST-API & MQTT-URLs** (*@Afrouper*, Fixes #57):
  - **Konsistente Kamera-Pfade**: Alle Kamera-REST-Endpunkte sind nun zusätzlich pfadbasiert unter `/api/cameras/<pfad>/...` erreichbar (`status`, `light`, `debug/command`, `sdcard/events`, `sdcard/events/<id>/thumbnail.jpg`, `video.mp4`). Die bisherigen Endpunkte (`/api/sdcard/events/...` und `?camera=<pfad>`) bleiben vollständig abwärtskompatibel erhalten.
  - **⚠️ Change (MQTT-Payload-URLs)**: `thumbnail_url` und `video_url` in den MQTT-Events (`event/recording`, `recording/latest` / `sensor.letzte_sd_aufnahme`) verwenden ab dieser Version das pfadbasierte Format `/api/cameras/<pfad>/sdcard/events/...`. Damit wird im Multi-Kamera-Betrieb verhindert, dass Thumbnail- und Video-Abrufe der zweiten (oder weiteren) Kamera fälschlicherweise auf Kamera 1 geroutet werden (und dort z. B. bei der L 625 ein `HTTP 501 Thumbnail not supported on this model` auslösen).
  - **Cache-Fallback für Legacy-URLs**: Aufrufe an `/api/sdcard/events/<id>/...` ohne `?camera=` prüfen bei Nichtfinden im Standard-Cache automatisch die lokalen Caches aller registrierten Kameras.

#### 📦 Bereits in Beta.1 bis Beta.5 enthalten
- **Sofia-Stream-Recovery, isolierter RTSP-Rückkanal, Zwei-Socket-OPTalk, H.265-Pipeline & `controlDemux` (L 620 / XLED CAM 1)** (*@szoux*, #89, #91, #92, #96, #97, #98, #99, Fixes #83)
- **Live-Keyframe-Snapshots (L 625 Vorschau) & Concurrency-/Sicherheits-Härtung** (*@Afrouper*, `beta.4`–`beta.5`)
- **L 625 Freeze-Schutz, Diagnose-Endpunkt (`debug_api`), RTSP-Kontinuität & Kamera-Einstellungen** (*@Grossmeister-T*, #84, #85, #86, #87, #88, #93)
- **Abhängigkeiten** (*@dependabot[bot]*, #90, #100, #101, #102)

## 1.6.0-beta.5

> **Hinweis:** Dieses Release fasst alle Neuerungen der Version 1.6.0 (Beta.1 bis Beta.5) zusammen.

### 🚀 Highlights & Neuerungen (v1.6.0)

#### 🆕 Neu in Beta.5
- **Sofia-Stream-Recovery & Client-Kompatibilität (L 620 / XLED CAM 1)** (*@szoux*, #96):
  - Automatische Wiederherstellung des nativen Sofia-Videostreams nach Socket-Abbrüchen (`OPMonitor Stop`, zweistufiger 15s-/30s-Watchdog, automatischer Port-554-Laufzeit-Fallback), Kaltstart-Warmup (`ResolveVideoCodec`/`PrepareDescribe`) für konsistente Codecs beim Erstkontakt, `Profile_Sub`-Schutz sowie ergänzte ONVIF-Operationen (`GetServiceCapabilities`, `GetOSDs`).
- **Isolierter RTSP-Rückkanal & Zwei-Socket-OPTalk (L 620)** (*@szoux*, #97):
  - Sitzungsbezogenes Interleaved-Channel-Tracking (`0-1`, `2-3`, `4-5`), Zwei-Socket-`OPTalk` (`MsgTalkClaimV2Req` 1434 + gechunkte `<=320`-Sample-PCMA-Frames 1432 inkl. 5s-Auto-Stop) und Lookup-basiertes G.711-Resampling (`-90 %` Heap).
- **Durchgehende H.265-Video-Pipeline & Sofortstart** (*@szoux*, #98):
  - Neues Paket `pkg/h265x` (RFC 7798) integriert H.265/HEVC gemeinsam mit H.264 in `videoPipe`: nahtlose SSRC/Sequenz-/Zeitstempel-Kontinuität, bedingter GOP-Cache (`instant_start` & Codec-Wechsel-Kulanz) sowie verlustfreie `>2s`-TCP-Pausen.
- **Entkoppelter Sofia-Kontrollsocket (`controlDemux`)** (*@szoux*, #99):
  - Ersetzt kurze Read-Timeouts und 150ms-Polling durch einen durchgehenden `io.ReadFull`-Background-Reader mit `Sequence`-/MsgID-Zuordnung sowie verzögerungsfreier Verarbeitung von `1582`-MCU-Telemetrie und `1500`-Bewegungsalarmen.
- **Live-Keyframe-Snapshots (L 625 Vorschau) & Stabilitäts-Härtung** (*@Afrouper*):
  - **HKSV-/ONVIF-Vorschau**: `SnapshotUri="true"` liefert echte Live-Keyframe-JPEGs (`LatestKeyframeAnnexB` + `FFmpegExtractor`) statt schwarzer 1×1-Platzhalter (Fallback auf Cache-Thumbnail bzw. `503 Retry-After: 2`, HTTP-Digest-Auth für `/api/sdcard/*`); schützt den L-620-Standby bei `>15s` Inaktivität.
  - **Concurrency- & Protokoll-Hardening**: Deadlock-freies `Client.Close()`, 2s-Timeout für `OPMonitor Stop`, 1-MiB-Demux-Payload-Limit, erweiterte Sequenz-Synchronisation (`<=1000`), exaktes Legacy-Token-Routing (`Profile_Main`/`Sub`), atomare EventBus-Updates und robuster Backchannel-Drop im Interceptor.
- **Abhängigkeiten** (*@dependabot[bot]*, #100, #101, #102):
  - `github.com/pion/webrtc/v4` (`4.2.26` → `4.2.29`), `github.com/eclipse/paho.mqtt.golang` (`1.5.1` → `1.5.2`) und `golang.org/x/time` (`0.14.0` → `0.16.0`) aktualisiert.

#### 📦 Bereits in Beta.1 bis Beta.4 enthalten
- **Xiongmai L 620 / XLED CAM 1 Leuchtensteuerung, Sofia-Einstellungen & HEVC/AAC SD-Wiedergabe** (*@szoux*, #91, #92, Fixes #83)
- **Sicherheits-, Concurrency- & Stabilitäts-Härtung** (*@Afrouper*, `beta.4`)
- **L 625 Freeze-Schutz durch einmalige `get_device_info`-Abfrage pro Session** (*@Grossmeister-T*, #93)
- **Xiongmai H.265 (HEVC) Live-Streaming & On-Demand-Standby** (*@szoux*, #89)
- **L 625 Diagnose-Endpunkt (`debug_api`), RTSP-Kontinuität, Kamera-Einstellungen & Diagnose-Sensoren** (*@Grossmeister-T*, #84, #85, #86, #87, #88)
- **Abhängigkeiten**: `github.com/pion/dtls/v3` von `3.1.15` auf `3.1.16` aktualisiert (*@dependabot[bot]*, #90).

### 🙏 Mitwirkende in diesem Release-Zyklus

- Ein herzliches Dankeschön an **@szoux** für die tiefgreifenden Verbesserungen rund um Xiongmai/L 620, Streaming-Recovery, H.265-Pipeline, OPTalk und `controlDemux` (PR #89, #91, #92, #96, #97, #98 und #99)!
- Ein riesiger Dank an **@Grossmeister-T** für die kontinuierlichen L-625-Erweiterungen, RTSP-Optionen und den Freeze-Fix (PR #84, #85, #86, #87, #88 und #93)!
- Ein herzliches Dankeschön an **@Afrouper** für Live-Keyframe-Snapshots sowie Concurrency- und Sicherheits-Härtung und an **@dependabot[bot]** für die Abhängigkeits-Updates (PR #90, #100, #101 und #102)!

## 1.6.0-beta.4

> **Hinweis:** Dieses Release fasst alle Neuerungen der Version 1.6.0 (Beta.1 bis Beta.4) zusammen.

### 🚀 Highlights & Neuerungen (v1.6.0)

#### 🆕 Neu in Beta.4
- **Xiongmai L 620 / XLED CAM 1 Leuchtensteuerung & Sofia-Einstellungen** (*@szoux*, #91):
  - **Zuverlässige Moduswechsel**: `SendMCUCommand` synchronisiert fehlende `1582`-Telemetriepakete nach seriellen Befehlen automatisch via `BFbU`-Statusabfrage. `SetLightMode` unterstützt alle drei Betriebsmodi (`Sensor`, `Dauerlicht`, `Aus`) inkl. automatischem Wiederholungsversuch; bei Socket-Fehlern wird die serielle Brücke (`OPTrans`) sauber zurückgesetzt.
  - **Kamera-Einstellungen & Diagnosen**: L 620 / XLED CAM 1 unterstützen nun Firmware-Version, SD-Karten-Belegung (`SystemInfo` / `StorageInfo`), Lautsprecher-Lautstärke, Zeitstempel-Einblendung, Bewegungserkennung, Bewegungsalarm-Ton, Aufnahmemodus sowie Kamera-Neustart in Home Assistant.
- **L 620 SD-Karten-Wiedergabe: HEVC & Standard-AAC-Tonspur** (*@szoux*, #92, Fixes #83):
  - **HEVC- & Audio-Muxing**: `sofiaDownloadDemuxer` und `FFmpegExtractor.MuxToMP4` unterstützen nun H.265/HEVC (`hvc1` mit exakter FPS aus `0xFC`-Headern) sowie eine standardmäßig gemuxte AAC-LC-Tonspur (`0xFA`, 8 kHz G.711 A-law) im Cache (Opt-out über `?audio=0` / `?audio=false`), inkl. HTTP-Range-Wiedergabe (`206 Partial Content`).
  - **Zuverlässigere Abrufe**: Exakte `Content-Length` erst nach dem MP4-Muxing, `±2 min`-Lookup für ältere SD-Aufnahmen, `latest`-Auflösung, `404`-Mapping bei fehlenden Aufnahmen und Single-Flight-Schutz (`429 Too Many Requests` bei parallelen Transfers).
- **Sicherheits-, Concurrency- & Stabilitäts-Härtung** (*@Afrouper*, `dev`):
  - **Sicherheit & Netzwerk**: Gehärtete ONVIF SOAP Pre-Auth-Prüfung (XML-Body-Parsing), 1-MiB-Body-Limit, HTTP-Timeouts, Entfernung sensibler Digest-HA1-Werte aus Debug-Logs sowie Tar-Extraktions- und Nil-Pointer-Härtung im Launcher.
  - **Concurrency & Deadlock-Schutz**: Mutex-Deadlock zwischen `SofiaStream.Stop` und `readLoop` behoben; Race-Conditions, Close-Panics und Socket-/Session-Resets in Nabto (CGo & Pure-Go), WebRTC (`SDCardManager`, `gatherComplete`), Xiongmai (Deadline-Leaks, Encryption-Reset, Download-Timeout), RTSP, MQTT, Logger und EventBus beseitigt.

#### 📦 Bereits in Beta.1 bis Beta.3 enthalten
- **L 625 Freeze-Schutz durch optimierte `get_device_info`-Abfrage** (*@Grossmeister-T*, #93):
  - `get_device_info` wird standardmäßig nur noch einmal pro Session abgefragt (verhindert L-625-Aussetzer nach ~328 Abfragen); optional über `device_info_interval_minutes` konfigurierbar.
- **Xiongmai H.265 (HEVC) Live-Streaming & Standby-Stabilität** (*@szoux*, #89):
  - Automatische H.265-Erkennung am I-Frame (Sofia-Stream & RTSP-Fallback), dynamische RTSP-/ONVIF-Profilumschaltung und stabiler 15s-On-Demand-Standby.
- **L 625 Diagnose-Schnittstelle & Rohbefehle** (*@Grossmeister-T*, #88):
  - Optionaler Diagnose-Endpunkt `POST /api/debug/command` (`debug_api: true`) mit Maskierung sensibler Zugangsdaten.
- **RTSP-Stream-Kontinuität & Video-Optionen** (*@Grossmeister-T*, #87):
  - Durchgehender RTSP-Stream über Session-Wechsel hinweg inkl. `hold_last_frame_seconds`, `instant_start`, Auflösungsprüfung (L 625) und `audio_codec: none`.
- **L 625 Kamera-Einstellungen, Diagnose-Sensoren & Wartung** (*@Grossmeister-T*, #84, #85, #86):
  - Entitäten für Zeitstempel, Lautstärke, Erkennung, Erkennungsrahmen, Personenerkennung, SD-Aufnahme, Licht bei Bildänderung, Firmware-Updates, Neustart, Diagnose-Sensoren, `switch.lowlight_switch` und zuverlässiger 10s-Bewegungs-Reset.

### 🙏 Mitwirkende in diesem Release-Zyklus

- Ein herzliches Dankeschön an **@szoux** für die umfangreichen Xiongmai-/L-620-Verbesserungen (PR #89, #91 und #92)!
- Ein riesiger Dank an **@Grossmeister-T** für die kontinuierlichen L-625-Erweiterungen und den Freeze-Fix (PR #84, #85, #86, #87, #88 und #93)!

## 1.6.0-beta.3

> **Hinweis:** Dieses Release fasst alle Neuerungen der Version 1.6.0 (Beta.1 bis Beta.3) zusammen.

### 🚀 Highlights & Neuerungen (v1.6.0)

#### 🆕 Neu in Beta.3
- **L 625 Freeze-Schutz durch optimierte `get_device_info`-Abfrage** (*@Grossmeister-T*, #93):
  - **Ursachenbehebung für periodische Kamera-Aussetzer**: Verhindert das Einfrieren der L 625 CAM SC nach rund 328 `get_device_info`-Abfragen seit dem letzten Neustart (ca. 4 Minuten Nichterreichbarkeit nach ~5,5 h bei minütlicher Abfrage, gemessen auf Firmware `0.1.2.31` und `0.1.4.6`).
  - **Session-basierte Abfrage**: `get_device_info` (WLAN-Signal, SD-Karten-Belegung, Firmware & Update-Status) wird standardmäßig nur noch einmal pro Session-Start abgerufen; Erkennungs- und Aufnahmeeinstellungen (`get_detect_data`, `get_record_setting`) werden weiterhin minütlich aktualisiert.
  - **Neue Konfigurationsoption `device_info_interval_minutes`** (`DEVICE_INFO_INTERVAL_MINUTES`, Standard: `0` = nur beim Verbinden, Bereich `0–10080`): Ermöglicht bei Bedarf eine Wiederholung in großen Abständen (z. B. `360` Minuten).

#### 📦 Bereits in Beta.1 & Beta.2 enthalten
- **Xiongmai H.265 (HEVC) Live-Streaming & Standby-Stabilität** (*@szoux*, #89):
  - Automatische H.265-Erkennung am I-Frame (Sofia-Stream Port 34567 & RTSP-Fallback Port 554) sowie dynamische RTSP- und ONVIF-Profilumschaltung (`H264` $\leftrightarrow$ `H265`).
  - Behobenes Sofia-Framing/Chunk-Handling, DVRIP-Resynchronisation, RFC-7798 Temporal-ID-Korrektur, stabiler 15s-On-Demand-Standby und defensives Klonen von `VPS`/`SPS`/`PPS`.
- **L 625 Diagnose-Schnittstelle & Rohbefehle** (*@Grossmeister-T*, #88):
  - Optionaler Diagnose-Endpunkt `POST /api/debug/command` (`debug_api: true`) mit automatischer Maskierung sensibler Anmeldedaten und Warnung bei fehlender Authentifizierung.
- **RTSP-Stream-Kontinuität & Video-Optionen** (*@Grossmeister-T*, #87):
  - Durchgehender RTSP-Stream über Kamera-Session-Wechsel hinweg inkl. Standbild bei Aussetzern (`hold_last_frame_seconds`), optionalem `instant_start`, automatischer Auflösungsprüfung (L 625) und `audio_codec: none`.
- **L 625 Kamera-Einstellungen, Diagnose-Sensoren & Wartung** (*@Grossmeister-T*, #84, #85, #86):
  - Neue Entitäten für Zeitstempel, Lautstärke, Erkennung, Erkennungsrahmen, Personenerkennung, SD-Aufnahme, Licht bei Bildänderung, Firmware-Updates, Kamera-Neustart, Diagnose-Sensoren (WLAN, SD-Karte, Firmware), `switch.lowlight_switch` sowie zuverlässiger 10s-Bewegungs-Reset.

### 🙏 Mitwirkende in diesem Release-Zyklus

- Ein riesiger Dank an **@Grossmeister-T** für den wichtigen Freeze-Fix in PR #93 sowie die kontinuierlichen und vielseitigen Erweiterungen in PR #84, #85, #86, #87 und #88!
- Ein herzliches Willkommen und vielen Dank an **@szoux** für die umfassende H.265-Implementierung und Fehlerbehebungen im Sofia-Streaming (PR #89)!

## 1.6.0-beta.2

> **Hinweis:** Dieses Release fasst alle Neuerungen der Version 1.6.0 (Beta.1 & Beta.2) zusammen.

### 🚀 Highlights & Neuerungen (v1.6.0)

#### 🆕 Neu in Beta.2
- **Xiongmai H.265 (HEVC) Live-Streaming & Standby-Stabilität** (*@szoux*, #89):
  - **Automatische H.265-Erkennung**: Erkennt H.265 (HEVC) zuverlässig am I-Frame auf dem nativen Sofia-Stream (Port 34567) sowie im RTSP-Fallback (Port 554) für XLED CAM 1 und L 620 CAM, auch wenn die Kamera in `Simplify.Encode` H.264 meldet.
  - **Dynamische RTSP- & ONVIF-Umschaltung**: Schaltet den angekündigten RTSP-Videotrack und die ONVIF-Profile (`H264` $\leftrightarrow$ `H265`) dynamisch um (vollständig schema-konform nach ONVIF Media v10 WSDL).
  - **Sofia-Framing & Chunks**: Korrigiert fälschlich verworfene Fortsetzungsblöcke mit Startbyte `{`, führt DVRIP-Resynchronisation bei verlorenen Paketgrenzen durch und behebt die RFC-7798 Temporal-ID in H.265-Aggregationspaketen (`nuh_temporal_id_plus1 != 0`).
  - **Stabiler On-Demand-Standby**: Reassembly-Puffer wird beim 15s-Standby geleert, während Audio-Transcoder, Packetizer und monotone RTP-Zeitstempel erhalten bleiben; sauberes Keyframe-Gating (`AwaitNextKeyframe`) bei neuen Zuschauern.
  - **Parameter-Härtung**: Defensives Klonen von `VPS`/`SPS`/`PPS` via `bytes.Clone(...)` und 2-Pass exact-first Token-Matching in ONVIF für fehlerfreies Multi-Kamera-Routing.
- **L 625 Diagnose-Schnittstelle & Rohbefehle** (*@Grossmeister-T*, #88):
  - Neuer optionaler Diagnose-Endpunkt `POST /api/debug/command` zur gezielten Fehleranalyse über den L 625 DataChannel (`debug_api: true`).
  - Automatische Maskierung sensibler Anmeldedaten (WLAN-Passwörter) und Sicherheitswarnung bei fehlender Authentifizierung.

#### 📦 Bereits in Beta.1 enthalten
- **RTSP-Stream-Kontinuität & Video-Optionen** (*@Grossmeister-T*, #87):
  - Durchgehender RTSP-Stream über Kamera-Session-Wechsel hinweg inkl. Standbild bei Aussetzern (`hold_last_frame_seconds`), optionalem `instant_start` und automatischer Auflösungsprüfung (L 625).
  - Neuer `audio_codec: none` für reine Videostreams ohne Ton- und Backchannel-Track.
- **L 625 Kamera-Einstellungen & Wartung** (*@Grossmeister-T*, #86):
  - Neue Entitäten für Zeitstempel (Ein/Aus & Position), Lautstärke, Kamera-Erkennung, Erkennungsrahmen, Personenerkennung, SD-Aufnahme, Licht bei Bildänderung, Firmware-Updates sowie Kamera-Neustart.
- **L 625 Diagnose-Sensoren & Grundlicht-Schalter** (*@Grossmeister-T*, #85):
  - Neue Diagnose-Sensoren für WLAN-Signal, SD-Karte (frei/belegt/Größe/Status) und Firmware sowie `switch.lowlight_switch` für das Grundlicht.
- **Bewegungserkennung & Stabilität** (*@Grossmeister-T*, #84, #86):
  - Befehlsantworten und Einstellungs-Bits werden nicht mehr als Bewegung gewertet; Bewegungspushes setzen sich nach 10 s zuverlässig zurück.

### 🙏 Mitwirkende in diesem Release-Zyklus

- Ein herzliches Willkommen und vielen Dank an **@szoux** für die umfassende H.265-Implementierung und Fehlerbehebungen im Sofia-Streaming (PR #89)!
- Ein riesiger Dank an **@Grossmeister-T** für die kontinuierlichen und vielseitigen Erweiterungen (Diagnose-Schnittstelle in PR #88 sowie RTSP-Kontinuität, Kamera-Einstellungen, Diagnose-Sensoren und Stabilitätsfixes in PR #84, #85, #86, #87)!

## 1.6.0-beta.1

### 🚀 Highlights & Neuerungen

- **RTSP-Stream-Kontinuität & Video-Optionen** (*@Grossmeister-T*, #87):
  - Durchgehender RTSP-Stream über Kamera-Session-Wechsel hinweg inkl. Standbild bei Aussetzern (`hold_last_frame_seconds`), optionalem `instant_start` und automatischer Auflösungsprüfung (L 625).
  - Neuer `audio_codec: none` für reine Videostreams ohne Ton- und Backchannel-Track.
- **L 625 Kamera-Einstellungen & Wartung** (*@Grossmeister-T*, #86):
  - Neue Entitäten für Zeitstempel (Ein/Aus & Position), Lautstärke, Kamera-Erkennung, Erkennungsrahmen, Personenerkennung, SD-Aufnahme, Licht bei Bildänderung, Firmware-Updates sowie Kamera-Neustart.
- **L 625 Diagnose-Sensoren & Grundlicht-Schalter** (*@Grossmeister-T*, #85):
  - Neue Diagnose-Sensoren für WLAN-Signal, SD-Karte (frei/belegt/Größe/Status) und Firmware sowie `switch.lowlight_switch` für das Grundlicht.
- **Bewegungserkennung & Stabilität** (*@Grossmeister-T*, #84, #86):
  - Befehlsantworten und Einstellungs-Bits werden nicht mehr als Bewegung gewertet; Bewegungspushes setzen sich nach 10 s zuverlässig zurück.

## 1.5.3

### 🛠️ Verbesserungen & Stabilität

- **Gemeinsame Cache-Nutzung für SD-Karten-Aufnahmen**:
  - ONVIF Profile G, REST-API (`/api/sdcard/events`) und Hintergrund-Syncer nutzen nun denselben Cache. Verhindert unnötige Festplattenzugriffe, schützt laufende Downloads und hält konfigurierte Bandbreiten-Limits zuverlässig ein.
- **Allgemeine Stabilität & Zuverlässigkeit**:
  - Mehrere Fehlerbehebungen und Aufräumarbeiten für einen noch stabileren Dauerbetrieb (u. a. beim Gegensprechen / 2-Wege-Audio, bei ONVIF-Bewegungsmeldungen, bei L-620-Streams und beim sauberen Beenden der Bridge).
  - ONVIF-Neustartbefehle werden nun an die L 625 CAM SC weitergeleitet, und in Home Assistant (MQTT) wird die aktuelle Bridge-Version angezeigt.

## 1.5.3-beta.2

### 🛠️ Stabilität & Codepflege

- **Allgemeine Stabilitätsverbesserungen**:
  - Mehrere kleine Fehlerbehebungen und Aufräumarbeiten für einen noch zuverlässigeren Dauerbetrieb.
  - Verbesserte Stabilität beim Gegensprechen (2-Wege-Audio), bei Bewegungsbenachrichtigungen und beim sauberen Beenden der Bridge.
  - ONVIF-Neustartbefehle werden nun korrekt an die L 625 CAM SC weitergeleitet, und in Home Assistant wird die aktuelle Bridge-Version angezeigt.

## 1.5.3-beta.1

### 🛠️ Verbesserungen & Bugfixes

- **Gemeinsame Cache-Nutzung im ONVIF- & REST-Server (#81)**:
  - Der ONVIF-Server (Profile G Suche & Standard-REST-Endpunkte `/api/sdcard/events`) nutzt nun dieselbe `RecordingCache`- und `CachedRecordingProvider`-Instanz wie der Kamera-Syncer, statt bei jeder Abfrage eine neue Instanz zu erzeugen.
  - Verhindert unnötige Festplattenzugriffe pro Anfrage, stellt die korrekte Anwendung des konfigurierten `sdcard_download_rate_limit_kbps` sicher und schützt laufende `.mp4.tmp`-Downloads vor versehentlichem Löschen durch parallele Abfragen.

## 1.5.2

### 🚀 Highlights & Neuerungen

- **SD-Karten-Aufnahmen & Vorschaubilder (L 620 CAM)**:
  - Vollständiger Abruf der Videoaufnahmen von der internen MicroSD-Karte und automatische Erstellung von 5-Sekunden-Vorschaubildern (Thumbnails) für die L 620 CAM.
  - Einstellbare Bandbreiten-Drosselung (`sdcard_download_rate_limit_kbps`, Standard: 400 KB/s) zum Schutz von Kamera-SoC und parallelem RTSP-Live-Stream.
- **Bewegungserkennung via SD-Aufnahmen**:
  - Neue Videoaufnahmen auf der Speicherkarte aktivieren automatisch für 10 Sekunden den Home Assistant Bewegungssensor (`binary_sensor.motion`) – ideal für Kameramodelle ohne lokalen Alarm-Push.
- **Erweiterte Licht- & Sensor-Steuerung in Home Assistant**:
  - Wiederaufnahme und Erweiterung der Entitäten für Nachlaufzeit (`number.duration`), Grundlicht-Helligkeit (`number.lowlight`) und Grundlicht-Dauer (`number.lowlight_duration`).
  - Vereinheitlichte Dämmerungsschwellen (2–2000 Lux) und zuverlässiger Tagbetrieb für alle Modelle.
- **Audio- & Streaming-Optimierungen**:
  - Störgeräusche (Knacken/Klopfen) im Live-Ton der L 620 CAM vollständig behoben.
  - Präzise A/V-Zeitsynchronisation (kein Zeitstempel-Drift) und optimierte RTSP-Digest-Authentifizierung für Home Assistant und FFmpeg.

## 1.5.2-beta.11

### 🚀 Features & Optimierungen

- **Rate Limiting & Hintergrund-Downloads bei aktivem Livestream (Fixes #74)**:
  - Ermöglicht den zuverlässigen Download von SD-Karten-Aufnahmen und die Erzeugung von Vorschaubildern (Thumbnails) auch bei 24/7 dauerhaft aktiven RTSP-Livestreams (Scrypted, Home Assistant, Frigate).
  - Neuer optionaler Konfigurationsparameter `sdcard_download_rate_limit_kbps` (Standard: 400 KB/s) drosselt den Download sanft über TCP-Flow-Control, um den SoC der L 620 CAM und das 2,4 GHz WLAN vor Überlastung und Paketverlusten zu schützen.
  - Dynamische Anpassung von Download-Timeouts und Socket-Deadlines basierend auf Dateigröße und Datenrate verhindert Timeouts bei gedrosselten Übertragungen.
  - Auf der L 625 CAM SC läuft der Download über den WebRTC-DataChannel nach der 35s-Schreibpause ungedrosselt durch, um ein Blockieren des internen Chunk-Puffers zu verhindern.
- **Home Assistant MQTT Auto-Discovery & Entitäten (Fixes #77)**:
  - Wiederaufnahme der in v1.5.0 versehentlich entfallenen Entitäten `number.duration` (Nachlaufzeit, 5–900 s) und `number.lowlight` (Grundlicht Helligkeit, 0–50 %).
  - Neue Entität `number.lowlight_duration` (Grundlicht Dauer, 0–12 h) mit modellübergreifender Umrechnung in der Bridge (Sekunden bei L 625, Stunden/Minuten bei L 620).
  - Korrektur ungültiger Material Design Icons (`mdi:light-flood-down` statt `mdi:flood-light`, `mdi:camera-retake` statt `mdi:camera-refresh`) zur fehlerfreien Darstellung in Home Assistant.

## 1.5.2-beta.10

### 🛠️ Verbesserungen & Bugfixes

- **Bereinigung der Event-Logs & Entkopplung**:
  - Beseitigt die Logflut und wiederholte 35-Sekunden-Wartezyklen nach neuen Videoaufnahmen.
  - Reduziert interne Statusmeldungen bei Bewegung auf die Debug-Ebene für eine saubere Logausgabe.
- **Stabilität & Reconnect bei der L 625 CAM SC**:
  - Laufende SD-Karten-Übertragungen werden beim Beenden der Bridge sauber gestoppt, um ein Blockieren der Kamera-Firmware zu verhindern.
  - Der Stream-Status wird erst nach erfolgreichem WebRTC-Verbindungsaufbau als bereit gemeldet.
  - Adaptiver Reconnect-Backoff schützt die Leuchte vor wiederholten Verbindungsversuchen bei Firmware-Hängern.

## 1.5.2-beta.9

### 🛠️ Verbesserungen & Bugfixes

- **Audio-Störgeräusche behoben (Fixes #74)**:
  - Beseitigt das permanente, rhythmische Klopf- und Knackgeräusch im Live-Audiostream der L 620 CAM für eine saubere Tonübertragung in Home Assistant, Scrypted und Apple HomeKit.
- **Dämmerungsschwelle & Tagbetrieb (Fixes #75)**:
  - Vereinheitlicht die Dämmerungswerte (2 bis 2000 Lux) und korrigiert die Schwellwerteinstellung bei der L 625 CAM SC.
- **Stabilität bei SD-Karten-Aufnahmen**:
  - Schützt aktive Live-Streams vor Rucklern, wenn im Hintergrund Videoaufnahmen von der SD-Karte synchronisiert werden.

## 1.5.2-beta.8

### 🛠️ Verbesserungen & Bugfixes

- **Bewegungserkennung über SD-Aufnahmen (Fixes #70)**:
  - Jede neu auf der SD-Karte gespeicherte Videoaufnahme schaltet nun zuverlässig den Bewegungssensor (`binary_sensor.motion`) in Home Assistant für 10 Sekunden ein – ideal für Modelle ohne lokalen Alarm-Push (wie die L 620 CAM).
- **Korrektur der Aufnahme-Reihenfolge (Fixes #70)**:
  - Behebt ein Problem bei der L 620 CAM, durch das ältere statt der neuesten Aufnahmen als aktuellste Aufnahme angezeigt und heruntergeladen wurden.
- **Stabilität & Video-Wiedergabe (Fixes #73, #74)**:
  - Behebt Hänger und Abbrüche bei der H.264-Videowiedergabe und Standbild-Vorschau bei Sofia-Kameras.

## 1.5.2-beta.7

### 🛠️ Bugfixes & Kompatibilität

- **RTSP-Authentifizierung für Home Assistant & FFmpeg (Fixes #64)**:
  - Optimierung der RTSP-Challenge-Header für Home Assistant (Generic Camera) und FFmpeg durch ausschließliche Bereitstellung von Digest MD5 (verhindert das Überschreiben von MD5 durch SHA-256 in FFmpeg und löst den `401 Unauthorized`-Fehler).
- **RTSP-Server Stabilitäts- & Log-Verbesserung (Fixes #70)**:
  - Unterdrückung von `write queue is full` Log-Meldungen bei langsamen oder stockenden TCP-RTSP-Clients durch dedizierten Error-Handler mit Drosselung auf Debug-Ebene.

## 1.5.2-beta.6

### 🎬 Features & Verbesserungen

- **Nativer SD-Karten-Download & Standbilder für L 620 CAM / XLED CAM 1 (Fixes #70)**:
  - Ermöglicht das Herunterladen von Videoaufnahmen der internen MicroSD-Karte direkt über das Sofia-NetIP-Protokoll (Port 34567).
  - Automatische Erstellung von Standbild-Vorschauen (`thumbnail_url`) und verlustfreies MP4-Streaming für Home Assistant und ONVIF Profile G NVRs.
- **Zentralisierte Medienverarbeitung**:
  - Vereinheitlichte Standbild-Extraktion und Video-Muxing für alle Kameramodelle (L 625 CAM SC und L 620 CAM).

## 1.5.2-beta.5

### ⏰ Features & Verbesserungen

- **ONVIF Uhrzeitsynchronisation (`SetSystemDateAndTime`)**:
  - Unterstützt das Einstellen von Datum und Uhrzeit über die Home Assistant ONVIF-Integration (*„Systemdatum und -uhrzeit einstellen“*).
  - Funktioniert für alle Modelle: Steinel L 620 CAM / XLED CAM 1 (Synchronisation der Hardware-RTC) und L 625 CAM SC (Zeitzonen- und Uhrzeit-Sync).
- **Multi-Kamera & Konfiguration**:
  - Unterstützung der Umgebungsvariable `CONFIG_PATH` für benutzerdefinierte Konfigurationspfade (z. B. in Docker Compose).
  - Automatische Bereinigung deutscher Umlaute in RTSP-Stream-Pfaden (z. B. `Haustür` $\rightarrow$ `haustuer`).

## 1.5.2-beta.4

### 🛠️ Bugfixes & Resilienz: SD-Karten Recording-Metadaten & L 620 Sync (Fixes #70)

- **Entkopplung von Metadaten-Meldung und lokalem Video-Download (`pkg/storage/syncer.go`)**:
  - Aufnahmen auf der SD-Karte werden nun auch dann zuverlässig an Home Assistant (`sensor.recording_latest` & `event.recording`) gemeldet, wenn das lokale Video-Caching für ein Modell deaktiviert ist oder nicht unterstützt wird (#70).
  - Erkennt `ErrFeatureDisabled` automatisch und schaltet nahtlos auf die direkte Kamera-Metadatenabfrage um.
- **Xiongmai Sofia (Steinel L 620 CAM) SD-Karten Stream-Harmonisierung (`pkg/xiongmai/sdcard.go`)**:
  - `StreamVideo` liefert nun standardkonform `storage.ErrFeatureDisabled` statt eines unvollständigen Stubs mit 0 geschriebenen Bytes, wodurch fehlerhafte `.failed`-Marker und `received 0 bytes of video data` Warnungen vermieden werden.
  - Dynamische Passwort-Auflösung via `GetEffectivePassword()`, falls kein separates Passwort in der Konfiguration hinterlegt ist.
- **Cache-Indexierung & Bereinigung (`pkg/storage/cache.go` & `cached_provider.go`)**:
  - `Count()`, `List()`, `Latest()` und Zeitstempel-Abfragen zählen `.failed`-Dateien nicht mehr als gecachte Videos und verhindern leere Dummy-Einträge.
  - Bereinigt beim Start automatisch verwaiste `.failed`-Dateien, die durch frühere 0-Byte-Versuche entstanden sind.
  - Bei `ErrFeatureDisabled` bricht das Pre-Loading sofort ressourcenschonend ab, ohne die SD-Karte oder den Festplattenspeicher zu belasten.
- **REST-API**:
  - Gibt bei nicht unterstütztem Direkt-Download HTTP 501 `NotImplemented` zurück.

## 1.5.2-beta.3

### 🛠️ Bugfixes & Resilienz: MQTT-Bewegungssensor, SD-Karten-Initialstatus & L 620 Alarm-Ingest (Fixes #70)

- **Initialer Status für MQTT-Bewegungssensor (`binary_sensor.motion`)**:
  - Sendet beim Start der Bridge, bei Reconnects und bei MQTT-Registrierung sofort den definierten Ruhezustand (`OFF`, retained).
  - Verhindert, dass der Sensor in Home Assistant dauerhaft als *„Unbekannt“* (`unknown`) angezeigt wird (#70).
- **Wiederherstellung des letzten Aufnahme-Status (`sensor.recording_latest`)**:
  - Beim Start der Bridge liest der Syncer automatisch die jüngste bereits im lokalen Cache vorhandene Aufnahme aus und übermittelt deren Zeitstempel und Dateiattribute an Home Assistant (#70).
  - Resilienter Startup-Sync: Versucht bis zu 45 Sekunden lang (im 3s-Takt), den Initial-Sync mit der Kamera auszuführen, anstatt nach einem einmaligen 3s-Sleep abzubrechen.
- **Xiongmai Sofia (Steinel L 620 CAM) Alarm- & Motion-Handling**:
  - Verarbeitet asynchrone `MsgAlarmReq` (1500) Alarme und beantwortet diese mit `MsgAlarmResp` (1501).
  - Meldet Bewegungsereignisse direkt an den internen EventBus (`SetMotion`) mit 10s Auto-Reset-Timer (#70).
- **Umfassende Testabdeckung**:
  - Neue Unittests für Initial-Status, Retained-Flags, Cache-Wiederherstellung und L 620 Alarm-Verarbeitung.

## 1.5.2-beta.2

### 🛡️ Autonomes Self-Healing & Smart Control-Plane Recovery für SD-Karten-Sync

- **3-Stufen-Eskalationsmodell für SDCard Control-Plane Hänger**:
  - Verhindert tagelange Endlosschleifen bei blockiertem Speicher-Daemon der Kamera (`get_event_list` Timeouts).
  - Stufe 1 (0–15 Min.): Video wird priorisiert und geschützt (`Preserving session`).
  - Stufe 2 (15–45 Min.): Exakte Protokollierung der Ausfalldauer und Timeout-Anzahl (`⚠️ SDCard control plane unresponsive for 25m...`).
  - Stufe 3 (ab 45 Min.): Automatischer Soft-Recovery Session-Reset, um den blockierten Kamera-Dienst aufzuräumen.
- **Loop-Schutz (`HasEverSucceeded`)**:
  - Kameras ohne SD-Karte (oder mit unformatiertem Medium) lösen niemals automatische Resets aus, um Reboot-Loops zuverlässig auszuschließen.
- **Schneller Soft-Reconnect (3 Sekunden Cooldown)**:
  - Bei Control-Plane Resets wartet der Treiber nur 3 Sekunden (statt 60s wie bei Hardware-Reboots). RTSP-Clients (Home Assistant, go2rtc) behalten ihre Verbindung.
- **Home Assistant Button Entität (`button.steinel_cam_reconnect`)**:
  - Neue Schaltfläche *„Kamera-Session neu aufbauen“* im Home Assistant Dashboard, um jederzeit per Knopfdruck einen Reconnect auszulösen.
- **Konfigurierbar**:
  - Neue Option `sdcard_recovery_timeout_minutes` (Standard: 45 Min., `0` = deaktiviert).

## 1.5.2-beta.1

### 🚀 Optimierungen & Bugfixes: Lampen-Steuerung, Modell-Erkennung & UI

- **L 625 CAM SC Lichtsteuerung & PIR-Erhalt**:
  - Das Ausschalten des Flutlichts über den Home Assistant Schalter (`light/set: OFF`) schaltet nun einheitlich in die Sensor-Automatik (`CmdLightAuto`), sodass der Bewegungsmelder nachts aktiv bleibt (statt die Leuchte und Sensorik komplett via `CmdLightOff` zu deaktivieren). Vollständiges Abschalten bleibt über den Modus `Aus` im Auswahlmenü weiterhin möglich.
- **L 620 CAM Nachtlicht-Dauer (all_night)**:
  - Korrektur der Parsing-Logik für `LowlightDuration == "all_night"`, sodass die 24-Stunden-Dauer korrekt verarbeitet und an Home Assistant übermittelt wird.
- **WLAN- & Reboot-Resistente Modell-Erkennung**:
  - Bei `camera_type: auto` führt die Port-34567-Prüfung nun bis zu 3 Verbindungsversuche mit kurzem Backoff durch, um Fehlklassifizierungen bei aufwachendem Wi-Fi oder Kamera-Neustarts zuverlässig zu verhindern.
- **Home Assistant UI-Optimierung (Zero Rubberbanding)**:
  - Optimistisches Status-Publishing für Helligkeit, Einschaltdauer, Nachtlicht, Dämmerung und PIR-Empfindlichkeit verhindert das Zurückspringen von Schiebereglern bei Latenzen im Netzwerk.

## 1.5.1

### 🐛 Bugfixes: L 620 Flutlicht-Status & SD/HD Auflösung

- **Home Assistant Flutlicht-Schalter Zustand (Issue #67)**:
  - Korrektur der MQTT-Statusmeldung bei Sensor-Automatik (`LampMode == 2`): Der Schalter `light.flutlicht` meldet nun korrekt `OFF`, wenn sich die Leuchte im Standby-/Sensor-Betrieb befindet.
  - Verhindert das automatische Zurückspringen des Schalters auf „AN“ nach manuellem Ausschalten in Home Assistant.
- **L 620 CAM Substream & Auflösungs-Umschaltung (Issue #67)**:
  - Unterstützung des nativen Sofia/DVRIP Substreams (`Extra1`) für `360p`-Auflösung anstelle von fest verdrahtetem `Main` (1080p).
  - Dynamisches Umschalten der Auflösung im laufenden Sofia-Videostream ohne parallelen RTSP-Ingest (Port 554), wodurch Bildzerreißer („Blitzer“) und RTP-Sequenzkollisionen behoben sind.

## 1.5.0

### 🚀 Hauptfeatures: Direktes L 620 Streaming & Multi-Kamera-Betrieb

- **Verbesserter Steinel L 620 CAM Support (Natives Sofia Streaming ohne RTSP)**:
  - **Direktes Streaming über Port 34567**: Zuverlässiger Empfang des H.264-Videostroms direkt über das native Xiongmai Sofia/NetIP-Protokoll (`OPMonitor`).
  - **Unabhängig von internem Port 554**: Keine Abhängigkeit mehr vom internen Kamera-RTSP-Dienst – auch ältere Firmware-Stände (z. B. 2019er `V4.03.R12`) mit geschlossenem Port 554 werden einwandfrei unterstützt.
  - **Ressourcenschonendes On-Demand-Streaming**: Die Videoübertragung von der Kamera wird nur bei aktiven RTSP-/ONVIF-Zuschauern gestartet und pausiert nach 15 Sekunden Leerlauf automatisch. Steuerungs- und Sensordaten bleiben 24/7 aktiv.
  - **Optimiertes Zwei-Wege-Audio (Gegensprechen)**: Automatische Transkodierung von PCMU (µ-law) zu PCMA (A-law) für den Lautsprecher der L 620 sowie thread-sichere Audioübertragung.
  - **Robuste Authentifizierung**: Zuverlässiger Login auch bei neueren Modellen via RSA-Verschlüsselung (`DVRIP-Xm030`).
- **Multi-Kamera-Unterstützung**:
  - Gleichzeitiger Betrieb beliebig vieler Steinel Kameras über eine einzige Bridge-Instanz und gemeinsame Ports (`:8554` RTSP, `:8000` ONVIF).
  - Vollständige Trennung von Event-Bussen, Supervisoren, RTSP-Pfaden (`/live`, `/<name>/live`), ONVIF-Kanälen und MQTT-Geräten.
  - Ausführliche Dokumentation und Konfigurationsbeispiele für Home Assistant und Docker finden sich in der [README.md](https://github.com/Afrouper/steinel-cam-bridge#readme).

## 1.5.0-beta.8

### On-Demand Streaming für L 620 CAM & Stabilitäts-Fixes

- **On-Demand Sofia Streaming für L 620 CAM (Issue #56)**:
  - Die Kamera-Videoübertragung über Port 34567 wird nur noch bei aktiven RTSP-Zuschauern gestartet (`OPMonitor Start`) und geht nach einer Nachlaufzeit von 15 Sekunden ohne aktive Clients in den Ruhezustand (`OPMonitor Stop`, 0 Pakete/s).
  - Die Steuerungs- und Telemetrieverbindung (Licht, Dimmer, Dämmerung, PIR) bleibt 24/7 dauerhaft aktiv.
- **Fix Reconnect Nil-Pointer-Crash (Issue #56)**:
  - Absicherung der Verbindungsbereinigung in `Client.Connect` bei fehlgeschlagenem Login.
- **SD-Karten-Abfrage Optimierung (Issue #56)**:
  - Begrenzung des initialen Abfragezeitfensters auf 4 Stunden und Auffrischung der Lese-Deadlines gegen Timeouts bei vollen Speicherkarten.

## 1.5.0-beta.7

### Multi-Kamera-Betrieb & L 620 CAM Anpassungen

- **Multi-Kamera-Unterstützung (Issue #57)**:
  - Paralleler Betrieb mehrerer Kameras über eine gemeinsame Bridge-Instanz (`cameras: [...]`).
  - Isolierte Event-Busse und Supervisor-Instanzen pro Kamera.
  - Streaming über getrennte RTSP-Pfade und ONVIF-Kanäle.
- **L 620 CAM – Video-Ingest & Stabilität (Issue #56)**:
  - AES-128-CBC Sitzungsverschlüsselung für `OPMonitor Start/Stop` und KeepAlive bei DVRIP-Xm030.
  - Behebung von Panics beim Verbindungsabbruch und TCP-Desynchronisationen bei SD-Karten-Abfragen (`OPFileQuery`).
- **L 620 CAM – Zwei-Wege-Audio / Gegensprechen (Issue #63)**:
  - Automatische Transkodierung von PCMU (µ-law) zu PCMA (A-law) für den Lautsprecher der L 620.
  - Fix für Audiodaten-Framing (Channel 0 für unverschlüsselte Audiodaten) und thread-sichere Socket-Übertragung.
  - Dynamische Aushandlung des Audioformats über `MsgTalkClaimV2Req`.

## 1.5.0-beta.6

### 🚀 Nativer Sofia Video Ingest über Port 34567 für Steinel L 620 CAM (Issue #56)

- **Natives H.264 Video-Streaming über Port 34567**:
  - Direkter Empfang des Videostroms über das native Xiongmai Sofia/NetIP-Protokoll (`OPMonitor` MsgID 1410 / 1412).
  - Vollständige Unabhängigkeit vom internen Kamera-RTSP-Port 554, der auf älteren Steinel L 620 CAM Firmware-Ständen (z. B. 2019er `V4.03.R12`) dauerhaft geschlossen ist.
  - Zuverlässiges Demuxing von I-Frames (`00 00 01 FC`), P-Frames (`00 00 01 FD`) und Fortsetzungs-Chunks sowie RFC 6184 konforme RTP-Packetierung.
- **Behebung des RSA-Login-Fehlers 124**:
  - Korrektur der Authentifizierung via `LoginType: "DVRIP-Xm030"` mit Plaintext-Outer-JSON und RSA-PKCS#1-v1.5-Verschlüsselung des 8-stelligen Sofia-Hashes (`PassWord`) sowie des 16-stelligen Sitzungsschlüssels (`CommunicateKey`).
- **Stabiler Dauerbetrieb & Bereinigung**:
  - Heartbeat-Intervall auf 15 Sekunden angepasst (für das 20-Sekunden `AliveInterval` der Kamera).
  - Entfernung überflüssiger `NetWork.RTSP` (1042) Aktivierungsbefehle beim Verbindungsaufbau.

## 1.5.0-beta.5

### 🐛 Fix Doppelter MQTT Auto-Discovery Publish beim Start

- **Pruning von unkonfigurierten Platzhalter-Geräten**:
  - Behebt ein Problem, bei dem auf Einzelkamera-Setups beim Verbindungsaufbau zum MQTT-Broker die Auto-Discovery Entities doppelt publiziert wurden.
  - Wenn die `DeviceID` bereits aus dem QR-Code bekannt war, verblieb ein anfänglicher Platzhalter mit technischer ID neben der regulär registrierten Kamera in der Geräte-Map.
  - Durch explizite Kennzeichnung und zuverlässige Bereinigung wird das Auto-Discovery beim Start nun garantiert exakt einmal pro Kamera publiziert.

## 1.5.0-beta.4

### 🐛 Stabilitäts-Fixes für den Multi-Kamera-Betrieb (Issue #57)

- **Instanzsicherer AAC-Audiotranscoder (`pkg/audio/internal/aac`)**:
  - Behebt einen `SIGSEGV` Absturz beim parallelen Kodieren von Audio-Streams mehrerer Kameras.
  - Die bisherige Abhängigkeit nutzte ein globales CGo-Handle (`C.VO_HANDLE`), das bei mehreren Kameras überschrieben wurde. Der neue Encoder kapselt das Handle strikt pro Instanz und ist vollständig nebenläufig und thread-sicher.
- **Zuverlässige Schlüssel-Pfade & `os.MkdirAll`**:
  - Behebt Warnungen (`no such file or directory`) beim Speichern neuer Schlüsseldateien für nachgelagerte Kameras (`data/<path>_client.key`).
  - Automatische Erstellung des Zielverzeichnisses (`os.MkdirAll`) vor dem Schreiben und konsistente Ableitung absoluter Pfade (`/data/<path>_client.key`).
- **Gezielte MQTT-Device-Aktualisierung pro Kamera**:
  - Behebt ein Problem, bei dem alle Kameras nach der Nabto P2P DeviceID-Erkennung mit dem Namen und den Topics der ersten Kamera überschrieben wurden.
  - Jede Kamera wird unter ihrem eindeutigen Pfad (`cam.Path`) registriert und bei der Erkennung isoliert aktualisiert. Name, Topics (`steinel/<DeviceID>/...`) und Entitäten in Home Assistant bleiben für jede Kamera exakt erhalten.

## 1.5.0-beta.3

### 🐛 Fix Gerätename & 100 % Namens-Abwärtskompatibilität

- **Wiederherstellung des ursprünglichen Home Assistant Gerätenamens**:
  - Behebt ein Problem aus Beta 2, bei dem bestehende Einzelkamera-Installationen in Home Assistant automatisch in "Steinel Camera 1" umbenannt wurden.
  - Ohne explizite Namensangabe meldet die Bridge in Home Assistant wie gewohnt den bewährten Namen `Steinel <Modell> (<DeviceID>)` (z. B. `Steinel L 625 CAM SC (de-xxxxxxx)`).
- **Optionaler `camera_name` Parameter**:
  - Auch für Einzelkamera-Setups kann nun direkt im Formular ein individueller Anzeigename festgelegt werden (`camera_name: "Einfahrt"` $\rightarrow$ `Steinel Einfahrt`).

## 1.5.0-beta.2

### 🚀 Vollwertiger Multi-Kamera-Betrieb (Issue #57)

- **Paralleler Betrieb beliebig vieler Kameras über eine einzige Bridge-Instanz**:
  - Konfiguration mehrerer Steinel-Kameras über den neuen Konfigurationsbereich **`cameras: [...]`** im Home Assistant Add-on.
  - Jede Kamera kann individuell konfiguriert werden (`name`, `camera_ip`, `camera_type`, `qr_code`, `camera_password`, `camera_user`, `rtsp_path`, etc.).
- **Keine zusätzlichen Server-Ports erforderlich**:
  - **RTSP (`:8554`)**: Paralleles Live-Streaming über getrennte URL-Pfade (z. B. `rtsp://<host>:8554/steinel-einfahrt`, `rtsp://<host>:8554/steinel-garten`). Profile T Zwei-Wege-Audio (Gegensprechen) wird zielgerichtet an den Lautsprecher der jeweiligen Kamera geleitet.
  - **ONVIF Profile S/T/G (`:8000`)**: Standardkonforme Bereitstellung getrennter Videoquellen (`VideoSource_1`, `VideoSource_2`) und Profile (`Profile_<pfad>_Main`, `Profile_<pfad>_Sub`) für NVR-Systeme (Synology Surveillance Station, Scrypted, Frigate, Home Assistant). Motion PullPoint-Events adressieren gezielt die jeweilige Kamera (`VideoSourceConfig_1`, etc.).
  - **MQTT (`:1883`)**: Auto-Discovery separater Home Assistant Geräte (`Steinel Einfahrt`, `Steinel Garten`) über eine gemeinsame MQTT-Verbindung unter kollisionsfreien Topics (`steinel/<DeviceID>/...`).
- **100 % Abwärtskompatibilität**:
  - Bestehende Einzelkamera-Konfigurationen (`camera_ip`, `qr_code`, `camera_mac` etc.) werden ohne manuelle Migration automatisch als primäre Kamera übernommen.
  - Standard-RTSP-Pfade `/steinel` und `/live` verbleiben als Alias auf Kamera 1.
- **Isolierte Supervisor-Lifecycles**:
  - Jede Kamera läuft in einer eigenen autonomen Überwachungs- und Reconnect-Pipeline. Timeouts oder Reboots einer Kamera beeinflussen die anderen Kameras in keiner Weise.

## 1.5.0-beta.1

### 🚀 Konfigurierbare ONVIF MAC-Adresse für Multi-Cam & Multi-Container (Issue #57)

- **Konfigurierbare Hardware-/MAC-Adresse (`camera_mac` / `-mac` / `CAMERA_MAC`)**:
  - Ermöglicht das Setzen einer individuellen MAC-Adresse für die ONVIF-Netzwerkschnittstelle (`GetNetworkInterfaces`).
  - Behebt Issue #57, bei dem mehrere Kamera-Instanzen auf demselben Host in Home Assistant aufgrund identischer MAC-Adressen als "Bereits konfiguriert" abgewiesen wurden.
  - Automatische Normalisierung und Validierung via `net.ParseMAC` (erlaubt diverse Notationen, Ausgabe erfolgt kanonisch in Großbuchstaben mit Doppelpunkten).
- **100 % Abwärtskompatibilität**:
  - Bleibt `camera_mac` bzw. `-mac` ungesetzt, meldet die Bridge wie bisher exakt `00:0C:43:00:01:02`.
  - Bestehende Einzelkamera-Setups in Home Assistant bleiben unterbrechungsfrei ohne Entity-Änderungen erhalten.

## 1.4.0

### 🚀 Steinel L 620 CAM Support & Frigate 2-Wege-Audio

- **Synchronisation mit v1.4.0 (Finales Release)**:
  - Übernahme des stabilen Release-Stands **v1.4.0**.
  - Vollständiger Abschluss der Beta-Zyklen `v1.3.11-beta.1` bis `beta.10`.
- **Vollständige Unterstützung für Steinel L 620 CAM**:
  - Nativer Treiber für die Xiongmai/Sofia-Plattform mit automatischer Modellerkennung (`auto`).
  - Umfassende Licht-, PIR-, Dämmerungs- und Nachlaufzeit-Steuerung über Home Assistant & MQTT.
  - Stabiler H.264-Videostream über RTSP und dynamische ONVIF Profile S/T Einbindung.
  - Autonomer Reconnect-Supervisor und Dial-Schutz für höchste Zuverlässigkeit bei Neustarts.
- **Frigate 2-Wege-Audio & Codec-Erweiterungen**:
  - Volle 2-Wege-Audio-Unterstützung (Talk Backchannel nach ONVIF Profile T) für Frigate, Scrypted und Home Assistant.
  - Unterstützung und automatische Transkodierung für AAC, G.711 µ-law (PCMU) und A-law (PCMA).
- **Stabilität & Systemoptimierungen**:
  - Konfigurierbarer SD-Karten-Sync (periodischer Hintergrund-Sync abschaltbar über `sdcard_sync_interval: 0`).
  - 100 % Passwort-Maskierung im gesamten Logging (CWE-312 Konformität).
  - Aktualisierte Pion WebRTC (`v4.2.24`) und Pion DTLS (`v3.1.15`) Abhängigkeiten.

## 1.3.11-beta.10

### 🛡️ L 620 CAM Resilienz & Hardening: RTSP Dial Short-Circuit, Sofia Reconnect-Supervisor & 100 % Passwort-Maskierung (Issue #45)

- **RTSP Port 554 Dial Failure Short-Circuit & Exponentieller Backoff**:
  - Wenn Port 554 der Kamera noch geschlossen oder unreachable ist (z. B. während des Kamera-Boots), bricht der Ingest beim ersten Verbindungsversuch (`connection refused` / `net.OpError`) sofort ab (`short-circuit`).
  - Überspringt alle nachfolgenden 11 URL-Kandidaten, anstatt die Kamera sequentiell mit Verbindungsversuchen und Timeouts zu fluten.
  - Wendet adaptiven exponentiellen Backoff (5s $\rightarrow$ 10s $\rightarrow$ 20s $\rightarrow$ 40s $\rightarrow$ 60s max) an, wodurch die Kamera nach Reboots sauber hochfahren kann, ohne durch TCP-Stürme überlastet zu werden.
- **Autonomer Sofia Reconnect-Supervisor (`superviseSofiaLoop`)**:
  - Die Steuerverbindung (Port 34567) wird nun durch einen eigenständigen Überwachungs-Worker im Hintergrund verwaltet.
  - Startet die Bridge parallel oder vor der Kamera, verbindet sie sich automatisch im Hintergrund, sobald Port 34567 erreichbar ist (ohne dass die Bridge neu gestartet werden muss).
  - Erkennt Verbindungsabbrüche und führt automatische Wiederverbindungsversuche mit Backoff durch.
  - Führt nach Reconnect vollautomatisch `EnableRTSP()`, `EnsureH264Encoding()` und MCU-State-Synchronisation durch.
- **Vollständige Passwort-Maskierung (CWE-312 Konformität)**:
  - Passwörter in Log-Ausgaben werden ausnahmslos zu 100 % durch Asterisks (`*`) maskiert. Es werden keinerlei Klartext-Zeichen (weder Anfang noch Ende) preisgegeben.
- **MQTT Initial-State Guarding**:
  - Beim Verbindungsaufbau zu MQTT (`OnConnect`) wird der Gerätestatus nur dann publiziert, wenn er bereits durch echte Kamera-Telemetrie befüllt wurde (`LampMode > 0 || Lux >= 2 || Highlight > 0`). Dies verhindert, dass Default-/Dummy-Werte ("Aus", 0 Lux) an Home Assistant gemeldet werden, solange die Kamera noch bootet.

## 1.3.11-beta.9

### 🎥 L 620 CAM Video-Streaming-Fixes: RTSP-Pfadreihenfolge, SDP-Validierung, Paket-Watchdogs & H.264-Erzwingung (Issue #45)

- **Kanonischer sauberer RTSP-Pfad als Kandidat #1**:
  - Der Pfad `rtsp://<ip>:554/user=admin_password=***_channel=1_stream=0.sdp` (ohne Query-Parameter) wird nun primär verwendet.
  - Verhindert das Überlaufen des internen URL-Puffers der Xiongmai-Firmware (`buffer length exceeds 64`), der bei `?real_stream` auftrat und zum Ausbleiben von RTP-Videopaketen führte.
  - Der Legacy-Pfad mit `?real_stream` dient weiterhin als Fallback an Position 2.
- **5-Sekunden Initial-Watchdog & 15-Sekunden Silence-Watchdog**:
  - **Sofortiges Failover**: Wenn nach dem `PLAY`-Kommando innerhalb von 5 Sekunden keine RTP-Videopakete von der internen Kamera eintreffen, wird der Kandidat sofort abgebrochen und auf den nächsten URL-Pfad umgeschaltet (verhindert endloses Hängenbleiben in `client.Wait()`).
  - **Dauerhafter Silence-Watchdog**: Bricht der RTP-Videostrom im laufenden Betrieb für mehr als 15 Sekunden ab, wird die Verbindung automatisch neu aufgebaut.
  - **Echtes Status-Logging**: Die Meldung `▶️ Streaming active` wird erst dann ausgegeben, wenn tatsächlich das erste Video-RTP-Paket empfangen wurde.
- **SDP-Track-Validierung & Format-Inspektion**:
  - Detailliertes Logging aller Mediatracks (Video & Audio) mit Codec, Payload-Type und Clock-Rate aus dem SDP der Kamera zur transparenten Diagnose.
  - Strikte Prüfung auf kompatible H.264-Videotracks; liefert die Kamera kein H.264, bricht der Ingest mit einer aussagekräftigen Warnung ab, anstatt einen leeren Stream zu öffnen.
- **Automatische H.264-Erzwingung via `Simplify.Encode` (MsgID 1040/1042)**:
  - Fragt beim Start die Video-Encoding-Konfiguration der Kamera ab.
  - Steht die Kamera auf H.265 (HEVC), konfiguriert die Bridge sie automatisch via `MsgConfigSetReq` auf `H.264`, um volle Kompatibilität mit RTSP, Home Assistant (go2rtc) und ONVIF Profile S zu gewährleisten.
- **Erweiterte Audio-Codec-Unterstützung**:
  - Unterstützt nativer AAC-Stream (`*format.MPEG4Audio`) direkt ohne erneute Transkodierung.
  - Unterstützt sowohl G.711 µ-law (`ProcessPCMU`) als auch A-law (`ProcessPCMA`, in europäischen Xiongmai-Modellen weit verbreitet) mit automatischer Transkodierung in AAC-LC.

## 1.3.11-beta.8

### 🛠️ L 620 CAM Bugfixes: Dämmerungsschwelle, 1080p Auflösung, RTSP-Aktivierung & ONVIF-Modell (Issue #45)

- **Dämmerungsschwelle: Startwert-Schutz & 2000 Lux Maximalwert**:
  - **Startwert-Schutz**: Verhindert das Senden von `0` an Home Assistant beim Start der Bridge vor dem ersten Eintreffen echter Telemetriedaten (`st.Lux >= 2`). Beseitigt die Fehlermeldung `"Invalid value ... 0 (range 2.0 - 1000.0)"`.
  - **Erweiterter Schieberegler**: Maximalwert der MQTT-Entität `lux_threshold` von 1000 auf 2000 lx angehoben, passend zur 26-Stufen-Wertetabelle der Steinel App.
- **Native 1080p Full HD Videoauflösung**:
  - Entfernung des veralteten Clampings auf 720p in `pkg/xiongmai/driver.go`. Die L 620 CAM behält nun 1080p Full HD als Standard-Hauptstream (`channel=1_stream=0`) dauerhaft über Add-on-Neustarts hinweg bei.
- **Automatische RTSP-Server-Aktivierung auf Port 554 & Ingest-Kandidaten**:
  - **SessionID im NetIP CONFIG_SET Payload**: Die Aktivierung des internen Kamera-RTSP-Servers (`NetWork.RTSP` MsgID 1042) enthält nun zwingend die von der Firmware geforderte `SessionID` sowie eine vorherige Statusabfrage via `MsgConfigGetReq` (1040).
  - **Erweiterte URL-Kandidaten & Fallbacks**: Automatischer Fallback auf leere/unauthentifizierte Passwörter sowie alternative Stream-Pfade (`/live/ch0`), falls der RTSP-Daemon der Kamera ohne Authentifizierung lauscht.
- **Dynamische ONVIF-Modellmeldung (`L 620 CAM`)**:
  - `GetDeviceInformation` meldet sich bei ONVIF-Clients (wie Home Assistant / go2rtc) nun dynamisch mit dem tatsächlichen Modellnamen (`L 620 CAM` bzw. `L 625 CAM SC`), anstatt statisch `L 625 CAM SC` auszugeben.
- **PIR-Empfindlichkeits-Mapping**:
  - Angleichung der 3 diskreten Stufen (3m, 6m, 10m) auch im generischen `driver.L620Driver`.

## 1.3.11-beta.7

### 🎯 L 620 CAM MCU-Telemetrie-Fragmentierung, Lux-Tabelle, Nachlaufzeit & Sensor-Modus (Issue #45)

- **TCP-Fragmentierungs-Puffer für MsgID 1582 (`MsgTransSerialData`)**:
  - **Fragment-Reassembly**: Löst das Problem, dass die L 620 CAM 12-Byte MCU-Telemetriestrings in zwei TCP-Paketen (z. B. 8 Bytes `"Bpbkbzac"` + 4 Bytes `"azOU"`) sendet.
  - Eingehende Fragmente werden thread-sicher gepuffert, bis das Abschlusszeichen `'U'` empfangen wird, und erst dann als vollständiger Frame verarbeitet.
  - Auch beim Auslesen ausstehender Telemetriedaten nach Abfragebefehlen (`"BFbU"`) werden gesplittete Pakete zuverlässig abgewartet und entleert.
- **26-Stufen Dämmerungsschwellen-Tabelle (Twilight Lux)**:
  - **Exakte Umkehrabbildung**: Implementierung der diskreten 26-Stufen-Tabelle (`2, 3, 5, ..., 100, 125, 150, 175, 200, ..., 2000` Lux) mit der von Steinel verwendeten Invertierungsformel (`progress = 25 - conv`).
  - Behebt die Anzeige falscher Lux-Werte (z. B. 175 Lux statt fälschlich 400 Lux bei Byte `'k'`).
  - Beim Setzen von Lux-Werten (`BX<char>U`) wird der nächstgelegene Tabellenwert ausgewählt und invertiert kodiert.
- **Präzise Nachlaufzeit-Berechnung (Stay-On Delay)**:
  - Das Nachlaufzeit-Byte gibt die Minuten direkt an (`delay = minutes * 60`). Die fehlerhafte `+1`-Addition wurde entfernt (z. B. Byte `'b'` = 1 Minute = 60s statt 120s).
  - Korrektur des Befehlspräfixes zum Setzen der Nachlaufzeit auf `"BT<char>U"` (gemäß App-Spezifikation).
- **Berechnung von Hauptlicht (Highlight) & Grundlicht (Lowlight)**:
  - **Highlight (Dimmstufe Hauptlicht)**: Umrechnung über Multiplikator 4 (`conv * 4`), geklammert auf 30–100 % (z. B. Byte `'s'` = 72 %, Byte `'r'` = 68 %).
  - **Lowlight (Grundlicht)**: Byte `'a'` = 0 % (Aus); Werte ab `'b'` skaliert auf 10–40 % mit `((conv - 6) * 30 / 19) + 10`. Setzbefehl sendet `"BLaU"` bei 0 %.
- **3-Stufen PIR-Reichweite (Distance)**:
  - Diskrete Mappings auf 3 m (33 % / `'k'`), 6 m (66 % / `'p'`) und 10 m (100 % / `'u'`).
- **Korrektur von Lampenmodus & PIR-Aktivität in Home Assistant**:
  - **Lichtstatus**: Modus 3 (`'d'`) = Dauerlicht (`LampMode = 1`), Modus 1 (`'b'`) = Sensor-Automatik (`LampMode = 2`).
  - **PIR-Sensor aktiv**: Der PIR-Sensor wird als aktiv gemeldet, wenn die Reichweite > 0 ist und der Modus nicht deaktiviert (`Mode != 0`) ist (beseitigt dauerhaft inaktiven PIR-Status).
- **Dokumentation in `AGENTS_L620.md`**:
  - Vollständiges Byte-Layout, Formeln und Protokoll-Details für zukünftige Entwickler und KI-Agenten dokumentiert.

## 1.3.11-beta.6

### 💡 L 620 CAM Hardware-MCU-Lichtsteuerung via OPTrans RS232 & Telemetrie (Issue #45)

- **Transparente OPTrans RS232 Schnittstelle (`MsgTransStartReq` / `MsgTransSendData`)**:
  - **Authentische Protokoll-Emulation**: Anstelle von ununterstützten `FbExtraStateCtrl`- oder `SerialPortsInfo`-Endpunkten nutzt die Bridge nun die transparente serielle NetIP-Schnittstelle der offiziellen Steinel App.
  - **Automatischer Bridge-Start**: Nach erfolgreichem Login wird der transparente RS232-Kanal (MsgID `1578` / `1579`) mit Session-AES-Verschlüsselung auf Kanal 1 automatisch initiiert.
- **Hardware-Modus-Steuerung des L 620 MCU-Lichts**:
  - **Modus-Umschaltung statt Bool-Flags**: Die L 620 Hardware-MCU steuert das Licht über Betriebsmodi. Ein- und Ausschalten erfolgt über standardisierte ASCII-Befehle via `MsgTransSendData` (MsgID `1572`):
    - **Licht AN (Dauerlicht)**: Sendet `"BMdU"` (Mode = 3 / Continuous Light).
    - **Licht AUS (Sensor-Automatik)**: Sendet `"BMbU"` (Mode = 1 / Auto-Sensor).
    - **Statusabfrage**: Fragt Konfiguration via `"BFbU"` ab.
- **Echtzeit-Telemetrie & Push-Benachrichtigungen (`MsgTransSerialData` 1582)**:
  - **Unverschlüsselte Telemetrie-Ingestion**: Die Kamera meldet MCU-Zustände (Distanz, Nachlaufzeit, Lux-Schwelle, Lichtmodus, Dämmerung, Sensorstufe) als unverschlüsselte 12-Byte-ASCII-Frames über MsgID `1582`.
  - **Whitelisting & Interception**: `MsgTransSerialData` (1582) und `MsgTransRecvData` (1580) sind in der Verschlüsselungs-Whitelist registriert; eingehende Telemetriepakete werden vom Socket-Reader abgefangen, geparst und synchronisieren den Bridge-Status (Home Assistant / MQTT) in Echtzeit.

## 1.3.11-beta.5

### ⚡ Concurrency-, RTSP-Backchannel- & SD-Karten-Stabilitäts-Update (Issue #48)

- **SD-Karten Single-Flight Query Lock**: 
  - Serialisiert gleichzeitige SD-Karten-Abfragen im `SDCardManager` sauber (`eventListQueryMu`) und verhindert das Überschreiben des internen Response-Channels sowie unnötige 15s-Timeouts bei parallelen Zugriffen (z. B. Syncer + ONVIF Profile G).
- **Vollständige Entkopplung von SD-Timeouts und Live-Streaming**: 
  - Ein träges SD-Karten-Dateisystem bricht niemals mehr den laufenden 1080p-Live-Stream ab (`sessCancel()`), solange H.264-Videopakete gesund fließen.
- **Adaptiver Syncer & Beseitigung redundanter Doppelabfragen**: 
  - Bei aktivem 24/7-RTSP-Streaming (z. B. Frigate / Scrypted) wird das periodische Hintergrund-Polling adaptiv auf 5 Minuten gedrosselt, um die schwache Kamera-CPU zu schonen (PIR-Events synchronisieren weiterhin sofort nach 35s Puffer).
  - Keine redundante zweite Upstream-Kameraabfrage mehr bei aktivem lokalen Speicher-Cache.
- **RTSP Single-Talker Lock & robustes Session-Tracking**: 
  - Exklusiver Single-Talker Mutex für 2-Wege-Audio: Nur ein Client kann gleichzeitig in das Mikrofon sprechen (automatische Freigabe bei Session-Ende).
  - Exaktes `ActiveClients`-Tracking: Zähler steigt nur bei `PLAY` und sinkt nur bei Schließen tatsächlich spielender Sessions (verhindert Zählerverfälschung durch Probe-Verbindungen).
  - Bidirektionale Authentifizierungs-Vererbung zwischen Session und TCP-Socket verhindert `wrong response on SETUP: 401` bei schnellen Reconnects in go2rtc.
- **MQTT Data Integrity Guard**: 
  - Unterbindet das Senden unvollständiger/leerer Recording-Events an Home Assistant.

## 1.3.11-beta.4

### 🔐 Transparente Session-AES-Verschlüsselung für Post-Login Steuerbefehle (L 620 CAM / Issue #45)

- **Transparente AES-128-CBC Payload-Verschlüsselung (JFTech / NetIP Spezifikation)**:
  - **Automatische Session-Aushandlung**: Signalisieren moderne Kameras (Firmware `V4.03.R12`) beim Login-Handshake via RSA-Claim die Unterstützung von `DataEncryptionType: {"AES": true}`, aktiviert die Bridge transparent die symmetrische Verschlüsselung für den weiteren Sitzungsverlauf.
  - **Spezifikationskonforme Kanal-1-Steuerung**: Post-Login Steuer- und Telemetriebefehle (Kanal 1, MsgID `1040` / `1042` Config-Get/Set, `1020` System-Info, `1006` Keepalive, `1440` SD-Karten-Abfragen) werden mit dem während des RSA-Handshakes generierten `CommunicateKey` verschlüsselt (AES-128-CBC, Zero-IV, PKCS#7 Padding, Base64-Kodierung mit Single-Null-Byte Terminierung).
  - **NotEncryptMsgID-Whitelist**: Exakte Einhaltung der NetIP-Whitelist (`NotEncryptMsgID`) – Authentifizierungs- (MsgID `1000`), Capability- (MsgID `1413`), Talk-Audio- (MsgID `1432`) und Medienströme verbleiben spezifikationsgemäß unverschlüsselt.
- **Nahtlose Antwort-Entschlüsselung**:
  - Eingehende Base64-kodierte AES-Payloads auf Kanal 1 werden automatisch erkannt, entschlüsselt und unverändert an die Subsysteme (MCU-Lichtsteuerung, Sensortelemetrie, Watchdog) weitergeleitet.
  - Beseitigt Ablehnungen von Konfigurations- und Statusabfragen (`CONFIG_GET`, `SYSTEM_INFO`) nach erfolgreichem Login auf modernen L 620 CAM Modellen.

## 1.3.11-beta.3

### 🛠️ NetIP-Paketframing, CommunicateKey & RSA-Kandidaten-Fallback für L 620 CAM (Issue #45)

- **NetIP-Protokoll- & Paket-Terminierung**:
  - **Präzise 1-Byte Null-Terminierung (`0x00`)**: Einkanalige NetIP-Pakete (Channel 1, MsgID `1000` / `1413`) werden nun spezifikationskonform mit einem einzelnen Null-Byte abgeschlossen (identisch zum Mitschnitt der Steinel CAM App), wodurch Dekodierungs- und Padding-Fehler der Kamera behoben werden.
  - **Kanal-Header-Parameter**: Setzt `TotalPkt: 0x63` (99) für NetIP-Signalisierungspakete.
- **Spezifikationskonformer `CommunicateKey`**:
  - Generierung eines 16-stelligen alphanumerischen Session-Keys (`[0-9A-Za-z]`) gemäß JFTech `CProtocolNetIP::NewLoginPTL` Spezifikation der offiziellen App (beseitigt Code 124 `LOGIN_ENC_PWD_NOT_SUP`).
- **JSON-Feldreihenfolge & RSA-Kandidaten-Fallback**:
  - Angleichung der `LoginReq`-Struktur (`UserName` vor `PassWord`).
  - **Erweiterte RSA-Passwortkandidaten**: Automatische Erprobung von Sofia 8-Zeichen Hash, Klartext sowie 32-Zeichen Hex-MD5 (Klein- und Großschreibung).
  - **Fehlertoleranter Fallback**: Kein vorzeitiger Abbruch bei Code 124 oder 129 – alle Kandidaten werden vollständig durchprobiert.

## 1.3.11-beta.2

### 🔐 Adaptive RSA/AES-Verschlüsselung & Straffung des Logins für L 620 CAM (Issue #45)

- **Adaptive Authentifizierungs-Aushandlung (JFTech / Xiongmai Sofia Protokoll)**:
  - **Capability-Probe vor Login**: Sendet ein `OPMonitor Claim` (MsgID `1413`) an die Kamera, um die unterstützten Sicherheitsverfahren abzufragen.
  - **Automatischer RSA-1024 + AES-128-CBC Handshake**: Antwortet die Kamera (wie bei Firmware `V4.03.R12`) mit `"RSA": true` und Public Key (MsgID `1414`), führt die Bridge **direkt im ersten Versuch** den geforderten verschlüsselten Handshake mit `LoginType: "DVRIP-FutureHome"` und `EncryptType: "MD5"` aus.
  - **Krypto-Spezifikation**: `UserName`, `PassWord` (Sofia 8-Zeichen Hash) und `CommunicateKey` (zufälliger 16-Byte Session-Schlüssel) werden mit RSA PKCS#1 v1.5 verschlüsselt; die äußere Payload wird mit AES-128-CBC (Pre-Shared Key, Null-IV, PKCS#7 Padding) geschützt und Base64-kodiert an MsgID `1000` gesendet.
- **Radikale Straffung der Login-Kandidaten**:
  - Bisherige 19 spekulative Varianten (Double-MD5, DVRIP-Web, Uppercase-Hashes) entfallen zugunsten der 4 Kern-Legacy-Varianten (Sofia 8-Zeichen Hash mit `DVRIP-Mobile`, Sofia 8-Zeichen Hash ohne `LoginType`, Plaintext, leeres Passwort).
  - Verhindert Reconnect-Verzögerungen und Fehlermeldungen (Ret 124) bei modernen Kameras vollständig.

## 1.3.11-beta.1

### 🔑 Erweiterte Login-Kandidaten & Firmware-Kompatibilität für L 620 CAM (Issue #45)

- **Erweiterte Login-Fallback-Matrix für Xiongmai Sofia Protokoll**:
  - **Authentifizierung ohne `LoginType`**: Direkte DVRIP-LAN-Authentifizierung auf Port 34567 für Standard-Firmwares.
  - **Standard 32-Zeichen Hex-MD5**: Unterstützung für neuere Xiongmai/JFTech-Firmwares (ab V4.03.R12) in Klein- und Großschreibung.
  - **Double-MD5**: Unterstützung für das Xiongmai Cloud-/Web-Format (`md5(md5(pass))`).
  - **Leere Passwörter**: Zusätzliche Varianten ohne `LoginType` für unkonfigurierte Werkskameras.
  - **Klarschrift-Passwörter**: Fallback-Kandidaten für Kameras, die Passwörter unverschlüsselt erwarten.
  - **RTSP-Stream-Ingest**: Fallback-Passwörter werden bei der Authentifizierung nun auch automatisch an den RTSP-Ingest übergeben.
- **Detaillierte Fehlercode-Diagnose**:
  - Benutzerfreundliche Aufschlüsselung der Xiongmai-Rückgabecodes (Code 100: Erfolg, 106: Ungültiges Passwort, 124: Nicht unterstützter Verschlüsselungsalgorithmus, 125: Benutzer existiert nicht, 126: Konto gesperrt, 127: Maximale Verbindungen erreicht, 128: Zugriff verweigert, 129: Passwort-Formatfehler).
- **Erweitertes Trace-Logging (CWE-312 konform)**:
  - Tiefgehende `logger.Trace`-Ausgaben für Client, Driver, RTSP-Ingest, Talk und Discovery zur schnellen Fehlerdiagnose vor Ort. Passwörter bleiben ausnahmslos maskiert.
- **Streaming MD5 Implementation**:
  - Umstellung auf Streaming-Verarbeitung via `hash.Hash` (`md5.New()` / `h.Write()`) zur CodeQL- und Standard-Konformität.

## 1.3.10

### 🚀 Synchronisation mit v1.3.10 (Release)
- Übernahme des stabilen Release-Stands **v1.3.10** (4m Watchdog-Backoff & bereinigtes mDNS Wake-up).
- Synchronisation mit dem offiziellen Haupt-Add-on bis zum Beginn des nächsten Beta-Zyklus (v1.3.11-beta.1).

## 1.3.9

### 🚀 Abschluss des Beta-Zyklus (Finales Release)
- Übernahme des stabilen Release-Stands **v1.3.9**.
- Synchronisation mit dem offiziellen Haupt-Add-on bis zum Beginn des nächsten Beta-Zyklus (v1.3.10-beta.1).

## 1.3.9-beta.8

### 🌐 Netzwerk-Health-Check, Wi-Fi Wake-up & Klare Reconnect-Diagnose

- **Automatischer Netzwerk-Health-Check bei Reconnects (`pkg/netprobe`)**:
  - Vor jedem erneuten Verbindungsversuch (bei Fehlversuchen im Supervisor-Backoff) sendet die Bridge nun gezielte Netzwerk-Probes (ICMP / System-Ping / Port-Probe) an die Kamera-IP.
  - **Wi-Fi Power-Save Wake-up**: Weckt das Funkmodul der Kamera aus dem Schlafzustand (IEEE 802.11 DTIM) und frischt den ARP-Cache im gesamten lokalen Netzwerk auf, bevor der eigentliche Nabto/WebRTC-Handshake beginnt.
- **Transparente Fehlerdiagnose & Handlungsanweisungen**:
  - *Kamera antwortet auf Ping*: Gibt die Latenz (RTT) aus und bestätigt, dass die IP-Verbindung steht und lediglich der interne Nabto-Daemon der Kamera noch initialisiert.
  - *Kamera antwortet NICHT*: Gibt eine deutliche Warnung inklusive einer 3-Punkte-Handlungsanleitung im Log aus (Stromversorgung/Wandschalter prüfen, WLAN-Signalstärke prüfen, DHCP-IP-Zuweisung im Router kontrollieren).

## 1.3.9-beta.7

### 🔐 Full-URL Digest-Kandidaten & Erweiterte Authentifizierungs-Diagnose (Issue #19)

- **Synthetisierung von Full-URL HA2-Kandidaten für NVRs (Synology Surveillance Station)**:
  - Bei HTTP Digest Authentication berechnen einige Clients (wie Synology Surveillance Station) den Hash \(HA2 = \text{MD5}(\text{method}:\text{digestURI})\) über die vollständige Ziel-URL (z. B. `http://<host>:<port>/onvif/device_service` oder `http://<host>/onvif/device_service`), deklarieren im Header jedoch nur die relative URI (`/onvif/device_service`).
  - Die Bridge synthetisiert nun automatisch alle Permutationen (relativer Pfad, Full-URL mit Host:Port, Full-URL ohne Port, HTTPS, Legacy RFC 2069 Fallback), um eine nahtlose Authentifizierung zu gewährleisten.
- **Erweiterte Fehlerdiagnose im Debug-Log**:
  - Sollte eine Authentifizierungsanfrage fehlschlagen (z. B. bei Passwort-Diskrepanzen), gibt die Bridge im Debug-Modus nun eine detaillierte Aufschlüsselung der eingehenden Digest-Parameter (User, Realm, Nonce, NC, Cnonce, QOP, Client URI, Host, Server HA1) sowie alle getesteten HA2-Kandidaten mit ihren erwarteten Response-Hashes aus.
  - Das Klartext-Passwort wird aus Sicherheitsgründen weiterhin niemals ausgegeben.

## 1.3.9-beta.6

### 📡 Dynamisches mDNS Wake-up, Key-Persistenz & Cloud-Rendezvous Fallback (Issue #25)

- **Dynamisches mDNS Wake-up für alle Kameramodelle & Device-IDs**:
  - Ersatz der bisher statisch auf die Entwicklerkamera verdrahteten mDNS-Aufweckpakete durch einen dynamischen Generator (`pkg/nabto/mdns.go`).
  - Sendet gerätespezifische Wake-up-Queries für `<ProductID>-<DeviceID>.local` sowie standardisierte `_nabto._udp.local`-PTR-Service-Scans via Unicast und Multicast.
  - Ermöglicht es beliebigen Kameras im Wi-Fi-Standby (wie `de-caxhbtmk` in Issue #25), das Aufweckpaket zu verarbeiten und den lokalen Nabto-UDP-Port 5592 zuverlässig zu öffnen.
- **Sofortige Key-Persistenz im CGo-Treiber**:
  - Im CGo-Treiber wird ein neu generierter EC-Private-Key nun sofort bei der Erzeugung auf die Festplatte (`/data/client.key`) geschrieben (analog zum Pure-Go-Treiber).
  - Verhindert das fortwährende Neuerzeugen von Keys bei vorübergehenden Verbindungsfehlern.
- **Freigabe des Nabto Cloud-Rendezvous Fallbacks**:
  - Die Direktverbindung zum lokalen Kamera-Port wird weiterhin mit höchster Priorität (0 ms Delay) aufgebaut.
  - Wenn lokales UDP im Netzwerk (z. B. durch 5GHz-WLAN, AP-Isolation oder Docker-NAT) nicht antwortet, kann das Nabto-SDK nun nahtlos via Cloud-Rendezvous über die Nabto-Basestation verbinden (analog zur offiziellen Steinel-App). Lokales-Only-Verhalten kann optional via `NABTO_REMOTE=false` erzwungen werden.
- **Verlängerung der Supervisor-Watchdog-Frist**:
  - Erhöhung des Shutdown-Watchdogs in `safeCloseDriver` von 3s auf 6s zur Vermeidung von Fehlalarmen auf langsameren Einplatinencomputern (Raspberry Pi).

## 1.3.9-beta.5

### 🛡️ Behebung des CGo-Lifecycle Deadlocks & SIGSEGV-Container-Crashes (Issue #25)

- **Sofortiger Abbruch über `nabto_client_stop` im CGo Nabto-Treiber**:
  - In `pkg/nabto/client.go:Close()` wird `nabto_client_stop(ctx)` nun unmittelbar als Erstes aufgerufen.
  - Laufende Verbindungsaufbauten (`connection_connect`), CoAP-Anfragen und virtuelle Streams brechen dadurch innerhalb von `< 1 ms` mit `NABTO_CLIENT_EC_STOPPED` ab, statt auf unvollständige Netzwerk-Timeouts zu warten.
- **Beseitigung von Race Conditions & Double-Free / SIGSEGV (Code 139)**:
  - Verhindert das Überleben von CGo-Hintergrund-Goroutinen über die 3-Sekunden-Watchdog-Barriere des Supervisors hinweg.
  - Das Freigeben von `conn` und `ctx` erfolgt erst, nachdem alle Worker-Routinen garantiert beendet sind.
  - Eliminiert den Container-Absturz und unkontrollierten Neustart bei nicht erreichbarer Kamera-IP.

## 1.3.9-beta.4

### 🛡️ Behebung des Supervisor-Stillstands & Non-Blocking Lifecycle im Pure-Go Treiber

- **Socket-First Close im Pure-Go Nabto Treiber (`NabtoPure`)**:
  - `Close()` schließt den physischen UDP-Socket nun unmittelbar als Erstes (`udp.Close()` & `udp.SetDeadline(time.Now())`).
  - Blockierte Kernel-Sockets im `ReadFrom` brechen sofort ab; Pion DTLS Worker hängen nicht mehr dauerhaft bei Verbindungsabbrüchen oder Neustarts der Kamera.
  - Das Schließen der DTLS-Sitzung (`conn.Close()`) erfolgt geschützt in einer Hintergrund-Routine mit Deadline, wodurch `Client.Close()` garantiert in < 1 ms zurückkehrt.
- **Entkopplung des CoAP Write-Locks & Einbindung in DTLS Write-Mutex**:
  - `c.mu` wird in `coap.Execute` nicht mehr während des Netzwerk-Writes gehalten, sodass `coap.Close()` ausstehende Anfragen unverzüglich abbrechen kann.
  - Einbindung des gemeinsamen Write-Mutex serialisiert CoAP-Pakete mit KeepAlive und Stream-Paketen sauber ohne Race Conditions.
- **Supervisor Watchdog-Barriere (`safeCloseDriver`)**:
  - Alle Schließvorgänge des Treibers in `pkg/driver/l625.go` sind nun durch ein 3-Sekunden-Hard-Timeout geschützt.
  - Sollte ein Treiber beim Verbindungsabbruch blockieren, bricht der Supervisor nach 3s ab, meldet den Zustand, aktiviert das Backoff-Intervall und startet den nächsten Verbindungsversuch zuverlässig.

## 1.3.9-beta.3

### 🛡️ Nabto Verbindungs-Robustheit, Deadlock-Beseitigung & 401 Track Diagnostics (Issue #25)

- **Beseitigung des Supervisor-Deadlocks bei Verbindungs-Abbrüchen (`cgo` Treiber)**:
  - Die CGo-Verbindung wird nun sofort bei Erstellung registriert, sodass ein Abbruch durch den Watchdog (35s-Timeout) `nabto_client_connection_close` aufruft, bevor auf den Abschluss von Threads gewartet wird.
  - Blockierende Connect-Aufrufe brechen umgehend ab; der Supervisor friert nicht mehr ein und führt planmäßige Reconnect-Versuche mit exponentiellem Backoff durch.
- **Erzwingung lokaler Direktverbindung im Nabto C-SDK**:
  - Durch die Konfiguration von `{"Remote": false, "ConnectTimeout": 20000}` werden parallele Cloud-Rendezvous-Versuche bei lokalen Kameras unterbunden, was Verbindungshänger in Docker-Umgebungen verhindert.
- **Präzise 401/403-Fehlerdiagnose bei `/webrtc/tracks` im Pure-Go-Treiber**:
  - Wenn die Kamera eine Medienabfrage mit 401 Unauthorized abweist (z. B. nach einem Factory Reset oder bei unautorisiertem Schlüssel), gibt die Bridge nun eine detaillierte `ERROR`-Meldung mit konkreter Handlungsanweisung aus (Schlüssel löschen, QR-Code konfigurieren, Initial-Pairing mit CGo durchführen).
- **Validierung des Track-Status im WebRTC-Bridge-Lifecycle**:
  - Statusüberwachung beim Öffnen des DataChannels warnt frühzeitig, falls die Medienaktivierung fehlschlägt.

## 1.3.9-beta.2

### 📹 Synology Surveillance Station ONVIF-Kompatibilität & PRE_AUTH Discovery (Issue #19)

- **Standardkonforme ONVIF Core Spec PRE_AUTH Freigaben**:
  - Synology Surveillance Station prüft beim Hinzufügen einer Kamera in Schritt 1 die unterstützten Dienste und Fähigkeiten noch vor der Eingabe von Zugangsdaten.
  - Unauthentifizierte Anfragen für `GetServices`, `GetServiceCapabilities`, `GetEndpointReference`, `GetScopes`, `GetDiscoveryMode` und `GetWsdlUrl` werden nun gemäß ONVIF-Spezifikation direkt beantwortet statt mit 401 Unauthorized abgewiesen.
  - Der Einrichtungsassistent von Synology bricht dadurch nicht mehr vorzeitig ab.
- **Erweiterte Device-Service-Methoden**:
  - `GetServiceCapabilities`: Liefert Netzwerk-, Sicherheits- (`UsernameToken`, `HttpDigest`) und System-Fähigkeiten der Bridge.
  - `GetServices`: Bettet bei Abfrage mit `<IncludeCapability>true</IncludeCapability>` dynamisch die Capabilities für TDS, Media, Events und 2-Way Audio ein.
  - `GetEndpointReference`: Liefert eine persistente URN-Endpunkt-Referenz (`urn:uuid:<DeviceID>`).
  - `GetWsdlUrl` & `GetNetworkDefaultGateway` implementiert.
- **Duale HA2-Berechnung bei HTTP Digest Authentication**:
  - Unterstützt NVRs und Clients wie Synology, die bei der Digest-Berechnung das HA2 über den relativen Pfad (`/onvif/device_service`) anstelle der vollen URL bilden.
  - Detailliertes Diagnose-Logging auf `DEBUG`-Level bei Authentifizierungsabweichungen (Username, Realm, Nonce, HA2).
- **Dependency Updates**:
  - Aktualisierung von `github.com/pion/rtcp` auf v1.2.18 (PR #41).

## 1.3.9-beta.1

### 🛡️ SD-Karten Stall Recovery, Poison-Pill Schutz & Control-Plane Watchdog (Issue #39)

- **Persistenter Poison-Pill Schutz mit `.failed`-Markerdateien**:
  - Schlägt der Download einer SD-Karten-Aufnahme 2-mal in Folge fehl (z. B. durch defekte Sektoren oder Flash-Lesefehler auf der Kamera), wird der Clip dauerhaft als fehlerhaft markiert (`<id>.failed` in `/data/recordings/`).
  - Die Synchronisationsschleife überspringt defekte Clips dauerhaft und verhindert, dass die Bridge die Kamera alle 2 Minuten erneut blockiert.
  - Automatisches FIFO-Housekeeping: Ältere `.failed`-Dateien werden bei Erreichen des Cache-Limits sauber gelöscht.
- **Control-Plane / SD-Card Health Watchdog**:
  - `SDCardManager` zählt aufeinanderfolgende Timeouts bei `get_event_list` (auch bei Context-Deadlines).
  - Bei erfolgreicher Antwort wird der Zähler sofort zurückgesetzt.
  - Treten **3 aufeinanderfolgende Timeouts** auf (~6 Minuten Totalausfall des Steuerkanals), löst die Bridge autonom einen WebRTC-Session-Reset aus.
  - Der Supervisor schließt WebRTC/DTLS, wartet 1 Minute Cooldown und verbindet frisch neu – die Kamera wird so verlässlich aus dem Deadlock befreit.
- **Adaptiver Download-Watchdog**:
  - Karenzzeit für das Eintreffen des ersten Chunks auf **25 Sekunden** erhöht (statt 10s), um langsamen SD-Karten genügend Zeit für Initial-Seek und Dateiöffnung zu geben.
  - Nach dem ersten Chunk bleibt der 10-Sekunden-Watchdog für laufende Chunks aktiv.
- **Entfernung des wirkungslosen `action: stop` Kommandos**:
  - Das Steinel-Protokoll unterstützt kein `action: stop` für `get_event_video` oder `get_snapshot`.
  - Abbrüche terminieren nun sauber lokal auf Bridge-Seite, ohne undefinierte Befehle an die Kamera zu senden.

## 1.3.8

### 🚀 Abschluss des Beta-Zyklus (Finales Release)
- Übernahme des stabilen Release-Stands **v1.3.8**.
- Synchronisation mit dem offiziellen Haupt-Add-on bis zum Beginn des nächsten Beta-Zyklus (v1.3.9-beta.1).

## 1.3.8-beta.7

### 🤫 Entrümpelung der Log-Ausgaben & Reduzierung des Default-Caches auf 5 Clips
- **Herabstufung interner Transfer- und Poll-Meldungen auf `DEBUG`**:
  - `[SDCard] 📋 Received event list with ...`: Die periodische 2-Minuten-Abfrage der SD-Karte loggt unter `INFO` nun überhaupt nichts mehr, wenn keine neue Aufnahme vorliegt.
  - `[CacheProvider] 📥 Pre-loading recording ...`, `[SDCard] 📥 Transfer started ...`, `[SDCard] ✅ Transfer completed ...` und `[Cache] 💾 Cached recording ...` wurden auf `DEBUG`-Level verschoben.
- **Prägnante `INFO`-Meldung pro neuer Aufnahme**:
  - Pro aufgenommenem Event wird nun genau **eine** Zeile mit Zeitstempel, Clip-ID, Dateiname, Dateigröße in MB und Thumbnail-Status geloggt:  
    `[INFO] [Recording Sync] 🆕 New recording cached: 1789844189 (event_1789844189.mp4, 6.6 MB, Thumb: true)`
- **Reduzierung des Standard-Aufnahme-Caches (`cache_recordings`) von 10 auf 5**:
  - Halbiert die anfängliche Ladezeit bei leerem Cache und spart Speicherplatz (ca. 35–40 MB).

## 1.3.8-beta.6

### 🐛 Fix 15-Sekunden-Disconnect im Pure-Go Nabto-Treiber (`pkg/nabtopure`)
- **Entfernen der künstlichen 15s-Deadline in `Stream.ReadMsg()`**:
  - `Stream.ReadMsg()` wartet nun passiv auf dem Signalisierungskanal, bis neue Nachrichten (z. B. Renegotiation Offers oder ICE-Updates) eintreffen oder der Stream aktiv geschlossen wird (`io.EOF`).
  - Dies entspricht exakt der offiziellen Semantik des Nabto C-SDKs (`nabto_client_stream_read_all`), das ebenfalls keinen Inaktivitäts-Timeout auf dem Signalisierungs-Stream besitzt.
  - **Behebt**: Den periodischen Verbindungsabbruch nach exakt 14–15 Sekunden (`Video track read ended: EOF`) und die dadurch abgewürgten SD-Karten-Downloads (`read/write on closed pipe`) bei Wahl von `nabto_driver: pure`.
  - **Absicherung**: Zusätzlicher Nil-Check für `s.client` in ACK-Sendeschleifen und neue Unit-Tests für passives Idle-Warten.

## 1.3.8-beta.5

### ⚡ Eliminierung von Chunk-Buffer Drops & Validierung der SD-Aufnahmen
- **Puffervergrößerung für binäre Chanks (`chunkChan`)**: Kapazität von 32 auf 1024 Chunks erhöht, um Packet-Drops bei schnellen SD-Übertragungen zu verhindern.
- **Backpressure & Drain**: Flusskontrolle in `HandleBinaryChunk` und vollständiges Entleeren (`drain`) aller gepufferten Chunks bei `action: "end"`.
- **Dateigrößen-Validierung & Auto-Purge**: Strikte Validierung der heruntergeladenen MP4-Größe gegen den Kamera-Index; automatische Bereinigung unvollständiger Dateien (`LoadExisting`) beim Bridge-Start.

## 1.3.8-beta.4

### 🏠 Dual MQTT Topic Pattern & Home Assistant Auto-Discovery
- **Dual Topic Pattern**: `event/recording` (nicht retained für Event-Automatisierungen) und `recording/latest` (retained für UI/State).
- **Home Assistant Sensor**: Automatische Discovery des Sensors `sensor.<deviceid>_letzte_sd_aufnahme` mit Zeitstempel als State und Video/Thumbnail-Metadaten als Attribute.
- **Thumbnail Self-Healing**: Automatisches Nachgenerieren fehlender Thumbnails für gecachte Videos beim Start.

## 1.3.8-beta.3

### 🐛 Fix Snapshot-Extraktion mit FFmpeg
- **Explizites MJPEG-Ausgabeformat (`-f mjpeg`)**:
  - Behebt den Fehler `Unable to choose an output format for '...jpg.tmp'`, indem das Ausgabeformat für FFmpeg explizit als MJPEG deklariert und temporäre Snapshot-Dateien als `.tmp_<id>.jpg` angelegt werden.
  - Ermöglicht das erfolgreiche Generieren von 5s-Snapshots und Dashboards-/Push-Thumbnails aus heruntergeladenen MP4-Clips.

## 1.3.8-beta.2

### 🛡️ Exponentieller Reconnect-Backoff & Schutz vor CPU-Überlastung bei Kamera-Events
- **Exponentieller Backoff im Supervisor (`pkg/driver/l625.go`)**:
  - Verhindert Reconnect-Stürme nach Kamera-Neustarts oder Verbindungsverlusten.
  - Statt alle 15 Sekunden stur anzufragen, greift nun ein abgestufter Backoff: 15 s -> 30 s -> 60 s -> 120 s (max. 2 Minuten).
  - Greift gleichermaßen für Pure-Go- und CGO-Treiber.
- **Erhöhte WebRTC ICE Grace Period (20 s statt 5 s)**:
  - Kurzzeitige WLAN-Jitter oder CPU-Spitzen während des MP4-Flash-Schreibens brechen die WebRTC-Sitzung nicht mehr nach 5 Sekunden ab.
- **Entzerrte Post-Motion SD-Karten-Abfrage (35 s)**:
  - Die Kamera zeichnet bei Bewegung 30-sekündige Videoclips auf. Die Wartezeit vor der Event-Synchronisation wurde von 20 s auf 35 s angehoben, sodass Befehle erst nach dem Schließen der MP4-Datei an die Kamera gesendet werden.
- **Deaktivierbare periodische SD-Karten-Synchronisation (`sdcard_sync_interval: 0`)**:
  - Durch Setzen von `sdcard_sync_interval: 0` kann die zyklische Abfrage der SD-Karte vollständig abgeschaltet werden (ideal für Scrypted-Nutzer, die HomeKit Secure Video nutzen).
- **ONVIF `SetSynchronizationPoint` & `Subscribe` Unterstützung**:
  - Standardkonforme Antworten für Scrypted-Anfragen zur Vermeidung von Fehlern im Log.

## 1.3.8-beta.1

### 🎞️ Lokaler Aufnahme-Cache, automatische Snapshot-Generierung & Housekeeping (Issue #30)
- **Lokaler Aufnahme-Cache (`cache_recordings`)**:
  - Hält standardmäßig die letzten 10 Video-Aufnahmen (`.mp4`, `.jpg`, `.json`) im schnellen lokalen Speicher vor (`/data/recordings`, ca. 80–150 MB).
  - Anfragen an die REST-API (`/api/sdcard/events`) und ONVIF Profile G werden mit 0 ms Latenz und ohne jegliche Belastung der Kamera-CPU direkt aus dem Speicher beantwortet.
  - Vollständig konfigurierbar (0–100, `0` deaktiviert den Cache).
- **Automatisches FIFO-Housekeeping**:
  - Bereinigt älteste Aufnahmen automatisch, sobald neue Aufnahmen hinzukommen oder die konfigurierte Kapazität überschritten wird.
- **Automatische 5s-Snapshot-Generierung (`FrameExtractor`)**:
  - Extrahiert bei neuen Aufnahmen automatisch einen 640px JPEG-Keyframe (Sekunde 5), ideal für Home Assistant Push-Benachrichtigungen und Lovelace-Vorschauen.
  - Modulares `FrameExtractor`-Interface mit isoliertem `FFmpegExtractor` (statisches Multi-Arch FFmpeg im Distroless-Container).
  - Stellt `thumbnail_url` in MQTT-Aufnahme-Events wieder her.
- **Range-Request-Support für Video-Streaming**:
  - Gecachte MP4-Videos unterstützen HTTP 206 Partial Content (`http.ServeFile`) für flüssiges Vor- und Zurückspulen in Browsern und Medienplayern.

## 1.3.7-beta.5

### 🔐 RFC 2617 HTTP Digest Authentication für ONVIF (Synology Surveillance Station)
- **HTTP Digest Authentication (ONVIF Core Spec 5.1.2)**:
  - Vollständige Implementierung von RFC 2617 HTTP Digest Authentication für alle ONVIF SOAP-Endpunkte (`/onvif/*`).
  - Synology Surveillance Station verweigert bei unverschlüsseltem HTTP die Übertragung von Passwörtern im Klartext (Basic Auth) und erzwingt HTTP Digest Auth. Die Bridge antwortet nun bei 401 Unauthorized mit einer RFC 2617 konformen Digest-Challenge (`qop="auth"`, `algorithm=MD5`).
- **Triple-Authentication auf SOAP-Ebene**:
  - Nahtlose Koexistenz aller drei Authentifizierungsstandards: HTTP Digest (Synology / ONVIF NVRs), HTTP Basic (einfache Skripte/Clients) und WS-Security UsernameToken (ODM / SOAP-Clients).
- **Zustandsloses Nonce-Management (`NonceManager`)**:
  - Nonces werden kryptographisch via HMAC-SHA256 signiert mit 5 Minuten TTL. Verhindert Replay-Angriffe und Memory-Leaks bei gleichzeitigen parallelen Requests.
  - Abgelaufene Nonces werden mit `stale=true` signalisiert, sodass Clients ohne Benutzerinteraktion transparent einen neuen Nonce anfordern.
- **Aktualisierte ONVIF Capabilities**:
  - In `GetCapabilities` wird `<tt:HttpDigest>true</tt:HttpDigest>` deklariert, um NVR-Systemen die Digest-Fähigkeit zu signalisieren.
- **Sicheres Logging**:
  - Bei Authentifizierungsfehlschlägen wird der Autorisierungstyp (z. B. `Digest (user: "syno")`) geloggt, Passwörter oder Hashes werden niemals im Log ausgegeben.
- **Apple Home / Scrypted Snapshot**:
  - Bleibt unverändert direkt aus dem Live-Videostream erhalten (keine fehlerhaften schwarzen Dummy-Bilder).

## 1.3.7-beta.4

### 🍏 Wiederherstellung Live-Snapshot in Apple Home / Scrypted
- **Entfernung von `GetSnapshotUri` & Dummy-Endpunkt**:
  - Da die Steinel-Kamera hardwareseitig keinen nativen Live-JPEG-Server besitzt, führte das Bereitstellen eines Dummy-Snapshot-Endpunkts dazu, dass Scrypted und Apple Home das Live-Framegrabbing aus dem RTSP-Stream deaktivierten und ein schwarzes Bild anzeigten.
  - Durch das Entfernen greift wieder das automatische, ressourcenschonende Keyframe-Grabbing von Scrypted/HomeKit direkt aus dem RTSP-Stream.
  - Alle Synology-Fixes (Duale Auth, `WWW-Authenticate`-Header, Schema-Korrektur von `<tt:Security>`, `GetNetworkProtocols`) bleiben vollständig erhalten.

## 1.3.7-beta.3

### 🎥 Synology Surveillance Station ONVIF Kompatibilität (Issue #19 & #33)
- **Vollständige HTTP 401 Challenge (`WWW-Authenticate`)**:
  - Sendet bei fehlender Authentifizierung den Header `WWW-Authenticate: Basic realm="Steinel ONVIF Bridge"`. Behebt die Meldung *„Vom Server wurde der Authentifizierungsheader '' empfangen“* in ODM und ermöglicht es Synology, die Zugangsdaten zu übermitteln.
- **Duale Authentifizierung (HTTP Basic + WS-Security)**:
  - SOAP-Endpunkte akzeptieren nun sowohl HTTP-Header-Credentials (`Authorization: Basic ...`) als auch WS-Security `UsernameToken` (`PasswordDigest` & `PasswordText`).
- **Snapshot-Endpoint (`/api/snapshot.jpg`) & `GetSnapshotUri`**:
  - Liefert ein valides JPEG-Testbild bei `GetSnapshotUri`, damit der Verbindungstest in der Synology Surveillance Station nicht am Thumbnail-Abruf scheitert.
- **gSOAP Schema-Konformität**:
  - `<tt:Security>` in `GetCapabilities` schema-konform in `<tt:Extension>` geschachtelt, um Parsing-Fehler im strikten C++/gSOAP-Client von Synology zu verhindern.
- **Erweiterte Setup-Aktionen**:
  - Liefert Standard-Antworten für `GetVideoSourceConfigurations`, `GetNetworkProtocols`, `GetHostname`, `GetDNS`, `GetNTP` und `GetDiscoveryMode`.
- **Transparenteres Logging**:
  - Abgelehnte Authentifizierungen und unbekannte SOAP-Aktionen werden jetzt auf `WARN`-Level mit Remote-IP geloggt.

## 1.3.7-beta.2

### 🔐 Authentifizierung & Zugriffsschutz (Issue #19 & #33)
- **Flexibler Bridge-Zugangsschutz (`bridge_user` & `bridge_pass`)**:
  - Neuer optionaler Benutzername- und Passwortschutz für RTSP-Stream, ONVIF und Web-REST-API.
  - Klare Trennung: `camera_user`/`camera_password` (Upstream zur Kamera) vs. `bridge_user`/`bridge_pass` (Downstream für Clients).
- **RTSP Server Authentifizierung**:
  - Standardkonforme Digest- (MD5/SHA256) und Basic-Authentifizierung via `gortsplib/v4`.
  - Korrekte RTSP `401 Unauthorized` Challenges mit `WWW-Authenticate` Header.
- **ONVIF WS-Security & NVR-Kompatibilität**:
  - Unterstützung für `PasswordDigest` (SHA-1 Nonce/Created Hash) und `PasswordText` mit zeitkonstanter Validierung (`subtle.ConstantTimeCompare`).
  - Neue ONVIF Device-Endpunkte `GetUsers` und `GetScopes` sowie `<tt:Security>` Capabilities beheben Verbindungsabbrüche mit der **Synology Surveillance Station** (Issue #33).
- **REST API Schutz**:
  - HTTP Basic Auth Middleware für `/api/status`, `/api/light` und `/api/sdcard/*`.
- **100 % abwärtskompatibler Fallback**:
  - Ohne konfigurierte Zugangsdaten bleibt der Zugriff ungeschützt, während ONVIF Dummy-Credentials für NVRs tolerant akzeptiert.

## 1.3.7-beta.1

### 🛡️ Verbindungsstabilität & Resilienz-Härtung
- **Toleranter Video-Watchdog**:
  - Schwellwert für Videostille von 6s auf 15s angehoben und Start-Grace-Period auf 15s erweitert.
  - Verhindert Fehlalarme und vorschnelle Session-Resets bei kurzen WLAN-Schwankungen oder I/O-Spikes der Kamera.
- **WebRTC ICE-Entprellung (`iceStateManager`)**:
  - 5-Sekunden-Karenzzeit bei flüchtigem `Disconnected`-Zustand: Kurze WLAN-Wackler erholen sich transparent, ohne dass die Verbindung getrennt wird.
  - Nur bei `Failed` oder `Closed` wird sofort beendet.
- **SD-Karten- & Flash-Schonung**:
  - Nach Bewegungserkennung wird das Abrufen der Eventliste 20 Sekunden verzögert, damit die Kamera das MP4-Video vollständig auf die SD-Karte schreiben kann (vermeidet I/O-Überlastungen).
  - Standard-Pollintervall von 60s auf 120s (2 Minuten) entspannt.
- **Reboot-Cooldown im Supervisor**:
  - Cooldown nach Stream-Abbruch von 30s auf 60s angehoben, um der Kamera während des Bootloader-/Kernel-Starts keine sinnlosen Handshakes zu schicken.

## 1.3.6-beta.6

### ⚡ Pragmatische Hot-Path Optimierungen (RTSP & Audio)
- **RTSP-Socket-Puffer**: Fester Lesepuffer im RTSP-TCP-Interceptor verhindert Speicherallokationen im laufenden Video-/Audio-Stream.
- **Effizientes Audio-Transcoding**: Wiederverwendbare Pufferstrukturen im Transcoder (G.711u $\to$ AAC) reduzieren CPU-Last und Speicherfragmentierung.
- **Code-Klarheit**: Maximale Performance bei vollem Erhalt der modularen Erweiterbarkeit für zukünftige Codecs und Kameramodelle.

## 1.3.6-beta.5

### ⚡ Pure-Go Nabto Buffer-Pooling & Storage-Harmonisierung
- **Zero-Allocation UDP-Framing**: Gepoolte Puffer im nativen Pure-Go Nabto-Treiber für minimalen Speicherbedarf bei kontinuierlichem Streaming.
- **Einheitliche SD-Karten-Fehler**: Standardisierte Fehlerbehandlung beim Abruf von Videoaufnahmen.
- **Konsistente Thumbnail-URLs**: Bereinigung leerer Thumbnail-Links zur Vermeidung von Fehlern in Home Assistant.

## 1.3.6-beta.4

### 🚀 Entflechtung des MQTT-Subsystems & EventBus
- **Modulares MQTT-Subsystem**: Aufteilung in fokussierte Module für Verbindungs-Lifecycle, Auto-Discovery, Status-Updates und Befehlsverarbeitung.
- **Dependency Injection**: Saubere Übergabe des EventBus an alle Dienste ohne globale Singleton-Zustände.

## 1.3.6-beta.3

### 🚀 Nabto Registry-Pattern & WebRTC-Modularisierung
- **Treiber-Registry**: Dynamische Registrierung von CGo- und Pure-Go Nabto-Treibern nach Go-Standard.
- **WebRTC-Modularisierung**: Aufteilung der WebRTC-Bridge in spezialisierte Module für Signalisierung, Medien-Ingest, Gegensprechen und Kamerabefehle.

## 1.3.6-beta.2

### 🏗️ Architektur-Modernisierung & Treiber-Abstraktion
- **Modulare Anwendungsstruktur**: Aufteilung der Hauptanwendung in dedizierte Pakete (`config`, `supervisor`, `app`).
- **Einheitliches Treiber-Interface**: Abstraktion für modellspezifische Logik (`L625Driver` und `L620Driver`) ohne globale Zustände.

## 1.3.6-beta.1

### 🚀 Strukturiertes Logging & Sicherheit
- **Zentrales Logging mit `log/slog`**: Modernes, strukturiertes Logging mit hierarchischen Log-Leveln (`trace`, `debug`, `info`, `warning`, `error`).
- **Neues Add-on Konfigurationsfeld**: `log_level` ersetzt das bisherige `debug`-Flag in den Add-on Einstellungen.
- **Sicherheits-Audit (CodeQL)**: Zuverlässiger Schutz sensibler Anmeldedaten im Sofia-Protokoll (CWE-312).

## 1.3.5

### 🐛 Kritischer Fix: Supervisor Reconnect Deadlock & Fast-Fail
- **Supervisor-Deadlock behoben**:
  - Wurde ein Verbindungsfehler oder Timeout empfangen, las der Supervisor den Result-Channel fälschlicherweise ein zweites Mal (`<-connectDone`, `<-portCh`, `<-streamCh`). Da der Kanal bereits im `select` geleert war, blockierte der Supervisor dauerhaft und führte keine automatischen Neuverbindungsversuche mehr aus.
  - Channels werden nun ausschließlich bei vorzeitigem Timeout oder Context-Abbruch per guarded Timeout-Select (max. 3s) geleert.
- **CGo Fast-Fail (`ConnectTimeout: 25s`)**:
  - Der interne Timeout des Nabto C-SDK für Verbindungsversuche wurde von 120s auf 25s (`ConnectTimeout: 25000`) gesenkt. Reagiert die Kamera während eines Reboots nicht, schlägt der Versuch nach 25s fehl und der Supervisor versucht es nach 15s Cooldown sofort erneut (statt 2 Minuten zu blockieren).

## 1.3.4

### 🛡️ Verbindungsstabilität & Lifecycle-Härtung
- **Entkoppelte Mutex & Sofort-Abbruch (CGo Treiber)**:
  - Bei Timeouts oder Verbindungsabbrüchen blockiert `client.Close()` nicht mehr auf laufenden C-SDK Netzwerk-Futures (`future_wait`).
  - `C.nabto_client_stop(ctx)` bricht alle wartenden C-SDK Aufrufe sofort ab.
  - Goroutinen werden per `sync.WaitGroup` kontrolliert beendet, wodurch überlappende C-SDK-Instanzen und doppelte Freigaben (`nabto_client_connection_free`) ausgeschlossen sind.
- **Supervisor-Timeout synchronisiert**:
  - Der Watchdog-Timeout im Supervisor wurde für CGo auf 150 Sekunden angepasst, um dem 120-Sekunden-Timeout des C-SDK ausreichend Puffer zu geben.
  - Striktes Goroutine-Draining stellt sicher, dass zu jedem Zeitpunkt maximal eine Verbindungsinstanz aktiv ist und der Kamera-Port 5592 nicht überflutet wird.
- **Kamera-SoC Entlastung (MicroSD Polling)**:
  - Das Standard-Intervall für die Hintergrundabfrage neuer SD-Karten-Aufnahmen (`sdcard_sync_interval`) wurde von 30 auf 60 Sekunden erhöht, um den Embedded-Prozessor der Kamera während gleichzeitiger Bewegungserkennungen und MP4-Encodings nicht zu überlasten.
- **Dokumentation**:
  - Sämtliche CLI-Flags (`-type`, `-user`, `-pass`, `-path`, `-nabto-driver`, `-use-cgo`, `-beta`) und Umgebungsvariablen sind nun vollständig dokumentiert.

## 1.3.3

### 🐛 Fehlerbehebungen & SD-Karten-Optimierung
- **SD-Karten Thumbnails & Hänge-Schutz (Issue #23)**:
  - Bei Kameras, die Aufnahmen als reine MP4-Dateien ohne separate JPEG-Dateien auf der SD-Karte ablegen (z. B. Steinel L 625 CAM SC), blockiert der Abruf von `/api/sdcard/events/{id}/thumbnail.jpg` nicht mehr in einem 10-Sekunden-Timeout. Die Bridge antwortet sofort mit `HTTP 501 Not Implemented`, wodurch die SD-Karten-Schnittstelle nicht blockiert wird.
  - Das MQTT-Event `steinel/.../recording` enthält das Feld `thumbnail_url` nur noch, wenn auch tatsächlich ein Snapshot vorhanden ist.
- **Aufnahmedauer (Duration)**:
  - Bei Ereignissen, bei denen die Kamera keine explizite `record_time` liefert (z. B. `0` s), wird die Standarddauer automatisch auf `30` Sekunden (die tatsächliche Clip-Länge der Steinel CAM) gesetzt.

## 1.3.2-beta.2

### 🚀 Neuerungen & Verbesserungen
- **CGo (`libnabto_client.so`) als empfohlener Standard-Treiber**:
  - `nabto_driver: "cgo"` ist nun der standardmäßig aktive Treiber für die Steinel L 625 CAM SC.
  - Verbindungsaufbau und WebRTC-Signaling erfolgen zuverlässig und extrem schnell (< 1 Sekunde).
  - Der native Pure-Go Treiber bleibt als experimentelle Option (`pure`) verfügbar.

### 🐛 Fehlerbehebungen & Stabilität
- **Signaling-Hang Absicherung & Timeout-Watchdogs**:
  - `Connect()` (30s), `GetSignalingPort()` (15s) und `OpenSignalingStream()` (15s) sind im Supervisor mit strikten Timeout-Watchdogs geschützt, wodurch ein stilles Hängenbleiben des Daemons ausgeschlossen ist.
  - Prominente Fehlerausgabe und Handlungsanweisung im Log bei Problemen im Pure-Go Modus.
- **Kamera-Socket Deadlock-Prävention**:
  - Bei Abbruch oder Timeout wird die DTLS-Session sauber via `close_notify` Alert beendet und der UDP-Socket non-blocking geschlossen, sodass der Port 5592 auf dem Steinel-SoC nicht mehr blockiert verharrt.
  - Thread-sichere DTLS-Schreibvorgänge (`writeDTLS`) verhindern Race-Conditions.
  - `CoAPClient.Close()` bricht wartende CoAP-Anfragen sofort ab.
  - RFC 7252 konforme CoAP-Optionen-Sortierung.

## 1.3.2-beta.1

### 🚀 Neuerungen & Verbesserungen
- **Konfigurierbarer Nabto Edge Treiber (`nabto_driver`)**:
  - Neue Option in den Add-on Einstellungen: Wähle zwischen `pure` (nativer Go-Stack, Standard) und `cgo` (Fallback unter Verwendung von `libnabto_client.so`).
  - Ermöglicht bequemes Umschalten und Diagnose bei Verbindungsproblemen direkt über die Home Assistant Web-UI.
- **Detailliertes Verbindungs- & Signaling-Logging**:
  - Klare Logausgabe beim Starten des Treibers (`[Driver] 🔧 Using C-SDK wrapper driver` vs. `[Driver] 🚀 Using native Pure-Go Nabto driver`) sowie bei den Einzelschritten des WebRTC-Signalings (Signaling-Port-Abfrage und Nabto-Stream-Aufbau).

### 🐛 Fehlerbehebungen & Stabilität
- **Stream-Hang Absicherung im Pure-Go Stack (`pkg/nabtopure`)**:
  - Schließt die Verbindung und alle abhängigen Streams bei Verbindungsfehlern im DTLS-Reader sofort sauber ab, anstatt Anfragen stumm blockieren zu lassen.
  - 15-Sekunden-Timeout für Signaling-Nachrichten (`ReadMsg`), um endloses Verharren bei ausbleibender Kamera-Antwort zu verhindern und einen kontrollierten Reconnect einzuleiten.

## 1.3.1

### 🐛 Fehlerbehebungen (Bugfixes)
- **SD-Karten Snapshot- & Thumbnail-Abruf (L 625 CAM SC)**:
  - Behebt ein Problem, bei dem das Abrufen von Snapshots/Thumbnails (`/api/sdcard/events/{id}/thumbnail.jpg`) zu einer 0-Byte-Datei führte.
  - Das interne Nabto DataChannel-Kommando `get_snapshot` nutzt nun die von der Kamera-Firmware erwartete Aktion `"event_start"`.
  - Robuste Fehlerbehandlung im HTTP-Server: Scheitert die Übertragung oder liefert die Kamera keine Daten, wird ein passender HTTP-Statuscode (500 / 404) anstelle eines 0-Byte `HTTP 200 OK` zurückgegeben.

## 1.3.0

### 🚀 Nativer Pure-Go Nabto Edge Client (100% C-SDK frei)
- **Eigenständiger DTLS 1.2 & CoAP Stack**:
  - Vollständige Reimplementierung des Nabto Edge Protokolls in modernem, reinem Go ohne Abhängigkeit von externen dynamischen Bibliotheken (`libnabto_client.so`) im Normalbetrieb.
  - Eigene Implementierung von Nabto-Framing, DTLS 1.2 Handshake (ECC NIST P-256), CoAP Request/Response und Stream-Transport.
- **Unterbrechungsfreier Dauerbetrieb (KeepAlive Heartbeat)**:
  - Automatischer 5-Sekunden Keepalive-Ping und 18-Byte Echo (`0x04 0x02` + 16-Byte Nonce) zur zuverlässigen Verhinderung von Kamera-Timeouts im Dauerbetrieb.
- **C-Wrapper als Fallback beibehalten**:
  - Der bewährte CGo-Wrapper (`pkg/nabto`) bleibt für maximale Abwärtskompatibilität und Fehlerdiagnose als konfigurierbarer Fallback (`USE_CGO_NABTO=true`) im Code erhalten.

### 🏠 Home Assistant MQTT & Supervisor-Verbesserungen
- **Supervisor Service Discovery (`X-Supervisor-Token`)**:
  - Automatische und direkte Ermittlung der Mosquitto-Broker-Zugangsdaten über die offizielle Home Assistant Supervisor API.
- **Benutzerfreundlicher Erstinstallations-Hinweis**:
  - Klarer Hinweis im Log bei Neuinstallationen, falls der Mosquitto-Broker im Supervisor noch nicht initial neu gestartet wurde.
- **Exakte 11-Zeichen Identifikator-Synchronisation**:
  - Strikte Formatierung und Extraktion von `DeviceId` (`de-XXXXXXXX`) und `ProductId` (`pr-XXXXXXXX`) zur nahtlosen Bindung an bestehende Home Assistant Entitäten.
- **MCU Telemetrie- und Steuerungs-Abgleich**:
  - Vollständige Verarbeitung aller eingehenden Base64 MCU-Pakete (`tran_report` und `tran_ctl`) zur verzögerungsfreien Aktualisierung von Licht, Dämmerungsschwelle, Nachlaufzeit und Sirene.

## 1.3.0-beta.8

### 🧹 Bereinigung & Benutzerfreundlicher Log-Hinweis
- **Aufgeräumte Supervisor MQTT-Erkennung**:
  - Direkte und performante Abfrage der offiziellen Supervisor-URLs.
- **Klarer Log-Hinweis bei Erstinstallation**:
  - Verständlicher deutscher/englischer Hinweis im Log, falls der Mosquitto-Broker nach einer Neuinstallation noch nicht initial neu gestartet wurde.

## 1.3.0-beta.7

### 🚀 Automatische Freischaltung des MQTT-Dienstes im Supervisor
- **Auto-Enablement via `POST /services/mqtt`**:
  - Sobald der Supervisor meldet, dass der MQTT-Dienst für das Add-on noch nicht freigeschaltet ist (`Service not enabled`), fordert die Bridge die Aktivierung automatisch an.
  - Ermöglicht eine nahtlose, vollautomatische Anbindung an den Mosquitto-Broker ohne manuelle Broker-Konfiguration oder Neustarts.

## 1.3.0-beta.6

### 🔍 Detaillierte Supervisor-API Fehlerdiagnose
- Exakte Ausgabe des Supervisor-Antworttexts im Log, um eventuelle Konfigurations- oder Dienstprobleme in Home Assistant sofort transparent zu machen.

## 1.3.0-beta.5

### 🛠️ Fix Home Assistant Supervisor MQTT Auto-Discovery & Exact 11-char DeviceID
- **Supervisor Header `X-Supervisor-Token`**:
  - Authentifizierung mit `X-Supervisor-Token` & `Authorization: Bearer` für direkte und automatische Mosquitto-Zugangsdaten-Ermittlung via `mqtt:want`.
- **Exakte 11-Zeichen Nabto ID-Extraktion**:
  - `DeviceId` und `ProductId` werden präzise auf 11 Zeichen (`de-m4yfowbr`, `pr-qtatbtbi`) gecrasht, um bestehende Home Assistant Entitäten 1:1 zu synchronisieren.
- **Explizites Logging bei Kamera-Verbindung**:
  - Bei erfolgreichem Connect werden die ermittelten Kamera-IDs direkt im Log ausgegeben.

## 1.3.0-beta.4

### 🛠️ Home Assistant MQTT Auto-Discovery & Status-Updates
- **Verbesserte Supervisor MQTT Auto-Discovery**:
  - Unterstützung für `172.30.32.2` (Standard-Gateway der Supervisor-API bei `host_network: true`), falls DNS-Namen wie `supervisor` im Host-Netzwerk nicht auflösbar sind.
  - Aussagekräftiges Logging beim Start (`[HA Addon] 📡 Auto-discovered Home Assistant MQTT service` oder entsprechende Hinweismeldung).
- **Automatische DeviceID-Erkennung via CoAP**:
  - Der Pure-Go Treiber ermittelt automatisch die reale `DeviceID` (`de-m4yfowbr`) und `ProductID` der Kamera über CoAP `/iam/pairing`, auch wenn die Kamera nur über IP ohne QR-Code konfiguriert wurde.
  - Der MQTT-Client passt Topics (`steinel/<deviceID>/...`) und Discovery-Konfigurationen dynamisch an, sodass bestehende Home Assistant Entitäten sofort als "Verfügbar" erkannt und aktualisiert werden.
- **Zuverlässiges MCU Status-Parsing**:
  - Alle über den DataChannel eingehenden Base64-Statusmeldungen der Kamera (`tran_report`, `tran_ctl`) werden geparst und synchronisieren Sensoren, Schalter und Helligkeitswerte sofort via MQTT und ONVIF.

## 1.3.0-beta.3

### 🚀 100% Pure-Go Nabto Edge Treiber (CGo & libnabto-Abhängigkeit entfernt)
- **Vollständige Eigenimplementierung des Nabto Edge Protokolls**:
  - **DTLS 1.2 Handshake**: Native Pion/DTLS-Anbindung mit ECC P-256 Schlüsseln, Nabto 16-Byte Paketframing (`0xF0`), CCM Cipher-Suites (`TLS_ECDHE_ECDSA_WITH_AES_128_CCM`) und ALPN `"n5"`.
  - **CoAP RFC 7252 Layer**: Pure-Go REST-Abfragen für `/p2p/webrtc-info`, `/iam/pairing` und `/webrtc/tracks`.
  - **Nabto Streaming Protocol**: Virtueller Multiplex-Stream (`AT_STREAM = 0x05`) für WebRTC-Signaling mit dynamischer Segmentgrößen-Aushandlung (256 Bytes).
- **Stabilität & KeepAlive**:
  - Vollständige 18-Byte Nabto KeepAlive-Paketbehandlung (`0x04 0x02` + Nonce-Echo) und periodischer 5s KeepAlive-Heartbeat zur Verhinderung von Verbindungsabbrüchen.
  - Entfernung künstlicher Read-Timeouts für dauerhaft unterbrechungsfreie Video- und Audio-Streams.
- **Bereinigtes Logging**:
  - Detaillierte Nabto/DTLS-Datagramm- und Stream-Traces werden nur noch im Debug-Modus (`debug: true`) ausgegeben.
- **Keine dynamischen C-Bibliotheken (`libnabto_client.so`/`.dylib`) mehr erforderlich**:
  - Geringerer Speicherbedarf, schnellere Verbindungsaufbauzeiten (< 100ms) und höhere Stabilität.
  - Vollständig kompatibel mit bestehenden Schlüsseldateien (`local_client.key`).
  - Standardmäßig aktiv; bei Bedarf kann über `USE_CGO_NABTO=true` auf den alten Treiber zurückgegriffen werden.

## 1.2.1

### 🧹 Logging-Bereinigung
- **Mute für MQTT Recording JSON Payloads**: Die ausführliche Protokollierung des vollständigen JSON-Payloads bei neuen Aufnahmen wird nur noch im Debug-Modus (`debug: true`) ausgegeben. Im Normalbetrieb genügt eine einzige kompakte Statusmeldung.

## 1.2.0

### 💾 Lokaler MicroSD-Speicherabruf & ONVIF Profile G (#17)
- **ONVIF Profile G Services**:
  - Vollständige Implementierung von Search (`/onvif/search_service`), Replay (`/onvif/replay_service`) und Recording (`/onvif/recording_service`).
  - Unterstützung für NVR-Systeme (z. B. Synology Surveillance Station, QNAP, Milestone) zum Abrufen, Synchronisieren und Abspielen lokaler Aufnahmen (Edge Storage Retrieval).
- **Unified Recording Engine**:
  - Modellübergreifende Abfrage lokaler SD-Karten-Aufnahmen für Steinel L 625 CAM SC (Nabto RPC) und Steinel L 620 CAM / XLED CAM 1 (Sofia `OPFileQuery`).
- **REST API Endpunkte**:
  - `GET /api/sdcard/events`: Liste der erfassten Aufnahmen (JSON).
  - `GET /api/sdcard/events/{id}/thumbnail.jpg`: Streaming des JPEG-Vorschaubilds.
  - `GET /api/sdcard/events/{id}/video.mp4`: Direktes Streaming des MP4-Videoclips mit `Content-Length`.
- **Home Assistant MQTT Event-Entität**:
  - Neue Entität `event.letzte_sd_aufnahme` (`event.steinel_<deviceID>_recording`) mit Event-Typen `["motion", "manual", "alarm", "record", "plan", "all"]`.
  - Initialer Abgleich beim Start zur sofortigen Befüllung der Entität.
  - Ressourcenschonender Hintergrund-Sync mit differenzieller Zeitabfrage (`start_time: lastSeenTime - 10s`) zur Minimierung der Payload.
  - Konfigurierbares Polling-Intervall (`sdcard_sync_interval`, Standard: 30 Sekunden).
  - Sofort-Trigger bei eingehenden Bewegungs- und Alarm-Signalen.

### 🔧 Verbesserungen & Optimierungen
- **Netzwerk-Adressierung**: Automatische Ermittlung der lokalen Bridge-IP für `thumbnail_url` und `video_url` in MQTT-Events.
- **Log-Bereinigung**: Verlagerung der periodischen Polling-Meldungen auf das Debug-Level (`debug: true`).

## 1.2.0-beta.4

### ⚡ Polling- & Log-Optimierung
- **Gezielte Polling-Abfragen (`startTime: lastSeenTime - 10s`)**: Nach dem initialen Sync fragt die Bridge beim 20s-Polling nur noch die Aufnahmen ab, die seit dem letzten erfassten Event hinzugekommen sind. Dadurch werden statt 1800+ Events pro Abfrage nur noch die tatsächlichen neuen Einträge (0 bis 1 Element) über WebRTC übertragen.
- **Sauberes Logging (Debug Level)**: Polling-Anfragen (`[SDCard] 🔍 Requesting...`, `[DataChannel] 📤 Sending...`) werden nur noch im Debug-Modus geloggt. Im normalen Betrieb werden ausschließlich neu gefundene Aufnahmen und MQTT-Publish-Events protokolliert.
- **Lokale Bridge-IP Ermittlung**: `thumbnail_url` und `video_url` verweisen nun automatisch auf die tatsächliche IP der Bridge im LAN statt auf die Kamera-IP.

## 1.2.0-beta.3

### 🔧 Fix Initialer SD-Aufnahme-Sync & Event-Typen
- **Epoch-0 Lookback**: Abfrage der neuesten Aufnahmen ohne 24h-Zeitbeschränkung, damit auch ältere Aufnahmen oder bei Zeitzonenunterschieden zuverlässig gefunden werden.
- **Erweiterte Event-Typen**: Unterstützung für `["motion", "manual", "alarm", "record", "plan", "all"]` bei der Home Assistant `event`-Entität.
- **Detailliertes Sync-Logging**: Protokollierung von gefundenen und publizierten SD-Karten-Aufnahmen im Add-on-Log.

## 1.2.0-beta.2

### 🔄 Automatischer MicroSD Recording Sync & Sofort-Trigger
- **Initialer Sync beim Start**: Lädt beim Start der Bridge sofort die neueste existierende Aufnahme von der MicroSD-Karte und veröffentlicht sie per MQTT nach Home Assistant (behebt den Status *„Unbekannt“* bei der Entität `event.letzte_sd_aufnahme`).
- **Hintergrund-Sync (20s Intervall)**: Erkennt neu auf die SD-Karte geschriebene Aufnahmen automatisch und pusht sie zuverlässig innerhalb weniger Sekunden nach Home Assistant.
- **Sofort-Trigger bei Bewegung/Alarm**: Verknüpfung mit Bewegungsmeldungen (DataChannel / MCU / ONVIF) für unmittelbare Abfrage nach Abschluss des Schreibvorgangs.

## 1.2.0-beta.1

### 💾 Lokaler MicroSD-Speicherabruf & Wiedergabe (#17)
- **Unified Storage Engine**: Einheitliche Schnittstelle zum Abruf von Event-Listen, Metadaten, Snapshots und Videos von der lokalen MicroSD-Karte.
- **REST API Endpunkte**:
  - `GET /api/sdcard/events`: Liefert Liste aller erfassten Bewegungs- und Alarmaufnahmen als JSON.
  - `GET /api/sdcard/events/{id}`: Metadaten einer einzelnen Aufnahme.
  - `GET /api/sdcard/events/{id}/thumbnail.jpg`: Direktes Streaming des JPEG-Vorschaubilds.
  - `GET /api/sdcard/events/{id}/video.mp4`: Direktes Streaming des MP4-Videos mit `Content-Length`.
- **ONVIF Profile G Services**:
  - Vollständige Implementierung von Search (`/onvif/search_service`), Replay (`/onvif/replay_service`) und Recording (`/onvif/recording_service`).
  - Unterstützung für NVR-Systeme (Synology Surveillance Station, QNAP, Milestone, Frigate).
- **Home Assistant MQTT Event-Entität**:
  - Auto-Discovery der Entität `event.steinel_<deviceID>_recording` mit direkten Download- und Thumbnail-Links bei jeder neuen Aufnahme.
- **Kamera-Treiber Unterstützung**:
  - Steinel L 625 CAM SC (Nabto WebRTC Engine)
  - Steinel L 620 CAM / XLED CAM 1 (Xiongmai Sofia Engine via `OPFileQuery`)

## 1.1.0

### 🎥 Steinel L 620 CAM & XLED CAM 1 Unterstützung (Initial Support)
- **RTSP Streaming Proxy & Audio-Transcoding**: Die Bridge fungiert nun als lokaler Streaming-Proxy für die **Steinel L 620 CAM** (Generation 1, Xiongmai-Architektur).
- **Signal-Multiplexing**: Das Kamerasignal wird von der Kamera abgegriffen und stabil für mehrere parallele Clients (z. B. Home Assistant, VLC, Frigate, Scrypted) über den integrierten RTSP-Server bereitgestellt.
- **Audio-Transcoding**: Automatische Enkodierung und Aufbereitung der Tonspur in AAC / PCMU.
- **Automatische Modellerkennung (`camera_type: auto`)**: Erkennt beim Start anhand der Netzwerkports selbstständig, ob eine L 620 (Port 34567) oder L 625 angesprochen wird (manuelle Auswahl über `camera_type: "l620"` oder `"l625"` möglich).
- 🧪 **Experimentelle Funktionen für L 620 CAM (Feedback erwünscht)**:
  - **Home Assistant MQTT Entitäten (Experimentell)**: Erste Implementierung zur Steuerung von Licht, Grundlicht, Dämmerungsschwelle, Nachlaufzeit und PIR-Distanz über den internen MCU-Seriellkanal (`OPTrans` RS232).
  - **2-Wege-Audio / Gegensprechen (Experimentell)**: Erste Unterstützung für den Audio-Rückkanal über RTSP / ONVIF Profile T an den Kameralautsprecher via `OPTalk`.
  - **UDP LAN-Discovery (Experimentell)**: Automatisches Auffinden von L 620 Kameras im lokalen Subnetz über UDP-Port 34569.

### 🚀 Allgemeine Verbesserungen & Fixes
- 🌐 **Flexibler RTSP-Server & Player-Kompatibilität**: Der integrierte RTSP-Server akzeptiert nun auch direkte Verbindungen **ohne Pfad** (`rtsp://<IP>:8554` / `rtsp://<IP>:8554/`) sowie Standard-Pfade (`/live`, `/steinel`, `/cam/realmonitor`). Behebt `404 Not Found`-Abbrüche in VLC, Frigate, go2rtc und QuickTime.
- 🛡️ **Sicherheit & Logging**: Zuverlässige Maskierung von Passwörtern und Authentifizierungs-Tokens in allen Log-Ausgaben und RTSP-Pfaden.

## 1.1.0-beta.11

- 🧹 **Bereinigung Dämmerungsschwelle (L 625)**: Entfernen des irreführenden statischen Sensors `sensor.lux` (*„Umgebungshelligkeit“*). Vollständiges Mapping der Kamera-Schaltschwelle auf den konfigurierbaren Slider `number.lux_threshold` (*„Dämmerungsschwelle“*, 2 - 1000 lx) mit bidirektionaler Zustandsrückmeldung.
- 🗂️ **Saubere Home Assistant Dashboard-Struktur**: Einstellungsregler (`lux_threshold`, `pir_sensitivity`, `duration`, `lowlight`, `resolution`) in die Kategorie **„Konfiguration“** verschoben; `pir_status` als **„Diagnose“** deklariert.
- 🧹 **Bereinigung Bewegungssensor**: Entfernen der unversorgten Entität `binary_sensor.motion` zur Vermeidung des Status *„Unbekannt“*.
- 🚨 **Echtzeit-Überwachung DataChannel**: Protokollierung eingehender Alarm- oder Bewegungs-Events für zukünftige Firmware-Erweiterungen.

## 1.1.0-beta.10

- 📢 **Fix Home Assistant Sirenen-Steuerung (L 625)**: Unterstützung von JSON-Payloads (`{"state":"ON"}`, `{"state":"ON","volume_level":0.8,"duration":2}`) auf dem MQTT-Topic `siren/set`. Behebt das Problem, dass Home Assistant Sirenen-Befehle fälschlicherweise als `play: false` interpretierte.
- 🔄 **MQTT Sirenen-Zustandsrückmeldung**: Sofortige Veröffentlichung des aktuellen Sirenen-Status (`ON`/`OFF`) auf `siren/state`.

## 1.1.0-beta.9

- 🛑 **MQTT Auto-Discovery Pause für L 620**: Temporäres Ausblenden von nicht funktionalen MQTT-Licht- und Sensor-Entitäten in Home Assistant für die Steinel L 620 CAM, bis das Steuerprotokoll finalisiert ist.
- 🎯 **Fokus auf stabilen RTSP & ONVIF Stream**: Bereitstellung von Video und Ton über RTSP Port 8554 und ONVIF Port 8000.

## 1.1.0-beta.8

- 🎥 **Natives Steinel / MotionEye RTSP-Pfad-Format**: Umstellung des RTSP-Stream-Clients auf das von der Steinel L 620 CAM erwartete Pfadformat (`/user=admin_password=<pwd>_channel=1_stream=0.sdp?real_stream`). Behebt `no authentication methods available` Fehler durch direkte Pfad-Authentifizierung.
- 🔄 **Multi-Pfad Ingest Fallback**: Automatisches Durchprobieren von HD (`stream=0`), SD (`stream=1`) und alternativen RTSP-URIs.
- 🛡️ **Erweiterte RTSP-URL-Maskierung**: Maskiert Passwörter auch in query-basierten RTSP-Pfaden zuverlässig in den Logs.

## 1.1.0-beta.7

- 🛡️ **Resilienter RTSP-Fallback-Modus**: Verhindert Startabbrüche bei Sofia-Auth-Mismatches (`Ret: 124`). Startet direkt den nativen 1080p RTSP-Stream auf Port 554 und übernimmt die vergebene SessionID für Licht- und MCU-Steuerungsversuche.
- ⚡ **Bereinigte Authentifizierungsmatrix**: Reduktion auf die 4 Kern-Authentifizierungsmodi zur Minimierung von Verbindungsverzögerungen.
- 🔒 **Sicheres Debug-Logging**: Maskierte Ausgabe des konfigurierten Passworts mit Zeichenanzahl (`Lin************* (16 chars)`).

## 1.1.0-beta.6

- 🔐 **Multi-Client & Multi-LoginType Authentifizierung**: Automatisches Testen aller LoginType-Varianten (`DVRIP-Web`, `Mobile`, `MobileDVR`, omitted) und alternativer Standard-Nutzer (`admin`, `default`, `root`).
- 🧹 **Automatische Input-Bereinigung**: Automatisches Entfernen von versehentlichen führenden/nachgestellten Leerzeichen oder Umbrüchen in Benutzername und Passwort.
- 📊 **Nummeriertes Kandidaten-Logging**: Detaillierte Protokollierung jedes einzelnen Authentifizierungsversuchs zur schnellen Analyse.

## 1.1.0-beta.5

- 🔑 **Fix DVRIP Login-Paketstruktur**: Umstellung der Login-Anfrage (`MsgID 1000`) auf die native flache DVRIP-Struktur (`EncryptType`, `PassWord`, `LoginType`, `UserName`). Behebt `Ret: 124` Fehler durch Vermeidung von verschachtelten JSON-Wrappern.
- 📡 **Vollständiger Audit aller DVRIP Message-IDs**: Korrektur der Nachrichten-IDs für Konfigurationsbefehle (`MsgConfigSetReq = 1040`, `MsgConfigGetReq = 1042`) und Heartbeat (`MsgKeepAliveReq = 1006`).
- 🛡️ **Graceful Logout & Session-Freigabe**: Senden von `OPUserLogout` (`MsgID 1002`) beim Stoppen des Treibers zur sofortigen Freigabe der Verbindung auf der Kamera.
- 🔍 **Erweitertes Debug-Logging**: Ausgabe der Rohantwort der Kamera im Debug-Modus zur transparenten Diagnose.

## 1.1.0-beta.4

- 🔄 **RTSP-Passwort-Synchronisation**: Automatische Übergabe des beim Sofia-Login bestätigten wirksamen Gerätepassworts an den internen RTSP-Stream-Client auf Port 554.
- 📋 **Detailliertes Auth-Attempt-Logging**: Transparente Protokollierung jedes einzelnen Authentifizierungsversuchs im Add-on-Log zur schnellen Fehlerdiagnose.
- 🌐 **Präzisierte UI-Beschreibungen (DE/EN)**: Klarstellung in den Home Assistant Einstellungsdialogen, dass das lokale Gerätepasswort (ab Werk leer) und nicht das App-Cloud-Passwort gemeint ist.

## 1.1.0-beta.3

- 🔑 **Multi-Varianten Authentifizierungs-Fallback**: Automatisches Durchprobieren aller Authentifizierungsformate bei Return-Code `124`. Behebt Login-Probleme, wenn das lokale Kamera-Passwort ab Werk leer ist (`""`), der Nutzer ein App-Cloud-Passwort eingetragen hat oder die Firmware Plaintext/Hex-MD5/Sofia-Hash erwartet.
- 📝 **Eindeutiges Authentifizierungs-Logging**: Die Bridge loggt transparent im Startlog, welche Authentifizierungsmethode erfolgreich war (`Sofia-Hash`, `empty password`, `Hex-MD5` oder `Plaintext`).

## 1.1.0-beta.2

- 🔐 **Fix Xiongmai Sofia Passwort-Hashing (`Ret: 124`)**: Implementierung des proprietären 8-Zeichen Sofia-Hash-Algorithmus (MD5-Bytepaar-Transformation) zur erfolgreichen Authentifizierung an der Steinel L 620 CAM.
- 💬 **Präzise Fehlerbeschreibungen**: Menschenlesbare Fehlermeldungen bei Login-Problemen (z. B. falsches Passwort, gesperrter Account).

## 1.1.0-beta.1

- 📷 **Steinel L 620 CAM / XLED CAM 1 Unterstützung**: Vollständige lokale Integration der älteren Kameragenerationen (Xiongmai Sofia TCP-Protokoll auf Port 34567).
- ⚡ **Zero-Touch RTSP-Aktivierung**: Automatisches Aktivieren des internen RTSP-Servers auf Port 554 der L 620 CAM beim Start der Bridge.
- 🎙️ **2-Wege-Audio (Gegensprechen)**: Weiterleitung des ONVIF / RTSP Profile T Audio Backchannels aus Apple Home, Scrypted und Home Assistant direkt an den Außenlautsprecher der L 620 CAM via `OPTalk`.
- 💡 **MCU-Steuerung & MQTT Auto-Discovery**: Volle Unterstützung aller Leuchten- und Sensor-Entitäten (Hauptlicht Ein/Aus, Dimmung 10–100%, Grundlicht/Nachtlicht 0–50%, Nachlaufzeit, Dämmerungsschwelle, PIR-Erfassungsreichweite).
- 🛡️ **Sicheres Credential-Masking**: Sichere Maskierung von Passwörtern in RTSP-Stream-URLs in Log-Ausgaben via standardkonformem `net/url.Redacted`.

## 1.0.1-beta.2

- 📦 **Kanonischer Go-Modulpfad (`pkg.go.dev`)**: Umstellung des internen Modulpfads von `steinel-cam-bridge` auf den offiziellen GitHub-Modulpfad `github.com/Afrouper/steinel-cam-bridge` zur Aktivierung der automatischen Dokumentations- und Paket-Indexierung auf [pkg.go.dev](https://pkg.go.dev/github.com/Afrouper/steinel-cam-bridge).

## 1.0.1-beta.1

- ⚡ **Native CGo Cross-Compilation**: Optimiertes Multi-Arch Docker-Build mit nativem Debian-Cross-Compiler (`aarch64-linux-gnu-gcc`) zur Beschleunigung des GitHub Actions Builds von ~9 Minuten auf unter 1 Minute (ohne langsame QEMU-Emulation).

## 1.0.0

- 🔊 **2-Wege-Audio (Gegensprechen)**: Volle Unterstützung für Gegensprechen aus Apple Home & Scrypted direkt auf den Lautsprecher der Steinel-Kamera via RTSP TCP-Interleaved Backchannel.
- 🎯 **Frontdoor-Audio Binding**: Native WebRTC-Bindung (`sendrecv`) an den Kamera-Transceiver `frontdoor-audio` mit `Status: OK` Signalisierungsbestätigung.
- ⏱️ **20ms Frame-Chunking**: Automatische Zerlegung von Audio-Bursts in exakte 20-ms-Frames (160 Bytes @ 8 kHz PCMU) für den internen DSP-Audio-Puffer der Kamera.
- 🔄 **Dynamisches & kollisionsfreies Pairing**: Eindeutige Registrierung als `steinel-bridge-<id>` mit automatischer `409 Conflict`-Auflösung und Retry-Loop.
- 🛡️ **Selbstheilung bei 401**: Automatische Erkennung und Bereinigung ungültiger Schlüsseldateien bei `401 Unauthorized` mit QR-Code-Prüfung.
- 🧹 **Ruhiges Logging**: Minimales Logging im Normalbetrieb (`debug: false`), detaillierte Diagnose bei `debug: true`.

## 0.10.4-beta.3

- 🔊 **2-Wege-Audio (Gegensprechen)**: Volle Unterstützung für Gegensprechen aus Apple Home / Scrypted auf den Lautsprecher der Steinel-Kamera via RTSP TCP Backchannel.
- 🎯 **Frontdoor-Audio Binding**: Lokaler Audio-Send-Track bindet direkt an den Kamera-Transceiver `frontdoor-audio` (`sendrecv`).
- ⏱️ **20ms Frame-Chunking**: Automatische Zerlegung großer Audio-Bursts in standardkonforme 20-ms-Pakete (160 Bytes @ 8 kHz PCMU) für den DSP der Kamera.
- 🔄 **Dynamisches Pairing**: Eindeutige Registrierung als `steinel-bridge-beta-<id>` mit automatischer `409 Conflict`-Auflösung.
- 🛡️ **Selbstheilung bei 401**: Automatische Erkennung und Bereinigung ungültiger Schlüssel bei `401 Unauthorized` mit QR-Code-Prüfung.
- 🧹 **Bereinigtes Logging**: Ruhiges Logging im Standardbetrieb (`debug: false`), detaillierte Diagnose bei `debug: true`.

## 0.10.4-beta.2

- 🔄 **Dynamische Client-Namen**: Wechsel von statischem `steinel-client` zu eindeutigen Präfixen (`steinel-bridge-beta-<id>`).
- 🏷️ **Explizite Beta-Erkennung**: Übergabe von `IS_BETA: "true"` über die Add-on-Umgebung.

## 0.10.4-beta.1

- 🎙️ **RTSP Listener-Interceptor**: Neuer transparenter TCP-Interleaved Audio-Interceptor ohne Upstream-Patches.

## 0.10.3

- 🐛 **Stabilitäts-Fix**: Behebung möglicher Nil-Pointer Panics beim Beenden von RTSP-Sessions.

## 0.10.2

- 🔊 **Gegensprechen TCP-Pipeline**: Erste Version des TCP-Interleaved Backchannels.
- 💡 **MQTT Entitäten**: Umstellung der Helligkeitssteuerung auf `number`-Entitäten.

## 0.10.1

- 🔒 **Sicherheits-Fix**: Berechtigungs- und Pfadkorrekturen für das Google Distroless Runtime-Image.

## 0.10.0

- 🚀 **Nativer Go-Launcher**: Autarkes Single-Binary mit automatischem SDK-Download ohne externe Abhängigkeiten.
