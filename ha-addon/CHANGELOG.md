# Changelog

Alle wichtigen Änderungen für das **Steinel CAM Bridge** Add-on werden hier dokumentiert.

## 1.6.0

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

## 1.5.3

### 🛠️ Verbesserungen & Stabilität

- **Gemeinsame Cache-Nutzung für SD-Karten-Aufnahmen**:
  - ONVIF Profile G, REST-API (`/api/sdcard/events`) und Hintergrund-Syncer nutzen nun denselben Cache. Verhindert unnötige Festplattenzugriffe, schützt laufende Downloads und hält konfigurierte Bandbreiten-Limits zuverlässig ein.
- **Allgemeine Stabilität & Zuverlässigkeit**:
  - Mehrere Fehlerbehebungen und Aufräumarbeiten für einen noch stabileren Dauerbetrieb (u. a. beim Gegensprechen / 2-Wege-Audio, bei ONVIF-Bewegungsmeldungen, bei L-620-Streams und beim sauberen Beenden der Bridge).
  - ONVIF-Neustartbefehle werden nun an die L 625 CAM SC weitergeleitet, und in Home Assistant (MQTT) wird die aktuelle Bridge-Version angezeigt.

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

## 1.4.0

### 🚀 Steinel L 620 CAM Support & Frigate 2-Wege-Audio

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
  - Aktualisierte Pion WebRTC (`v4.2.24`) und Pion DTLS (`v3.1.15`) Abhängigkeiten und Sicherheitsverbesserungen.

## 1.3.10

### 🛡️ Autonomer Watchdog-Backoff & mDNS Wake-up Bereinigung

- **Autonomer Watchdog-Reboot Backoff (`pkg/driver/l625.go`)**:
  - `maxReconnectDelay` von 120s (2m) auf 240s (4m) erhöht (`CalculateBackoff`: 15s -> 30s -> 60s -> 120s -> 240s max).
  - Gibt der Kamera bei eingefrorenem Nabto/DTLS-Stack das notwendige 4-Minuten-Ruhefenster, damit der interne Firmware-Watchdog die Kamera selbstständig neu startet (ca. 3m55s), ohne dass ein manuelles Trennen vom Stromnetz erforderlich ist.
- **mDNS Wake-up Protokoll-Bereinigung (`pkg/nabto/mdns.go`)**:
  - Entfernung von Port 5592 aus den mDNS-Query-Zielen in `SendWakeup`.
  - Verhindert das Senden von rohen DNS-Abfragepaketen an den DTLS-1.2-Port der Kamera, wodurch fehlerhafte Socket-Zustände im Nabto-Daemon der Kamera vermieden werden.
  - Wake-up-Pakete werden ausschließlich spezifikationskonform über Unicast und Multicast an Port 5353 gesendet.

## 1.3.9

### 🚀 Synology ONVIF-Kompatibilität, Nabto-Resilienz, Netzwerk-Prober & SD-Stall-Recovery

- **Vollständige Synology Surveillance Station Kompatibilität (Issue #19)**:
  - **ONVIF PRE_AUTH Spezifikationskonformität**: Erlaubt unauthentifizierte Dienst- und Fähigkeitsabfragen (`GetServices`, `GetServiceCapabilities`, `GetEndpointReference`, `GetScopes`, `GetDiscoveryMode`, `GetWsdlUrl`, `GetSystemDateAndTime`), sodass Synology-Kamera-Einrichtungsassistenten vor der Passworteingabe nicht mehr abbrechen.
  - **Erweiterte Device-Service-Methoden**: Implementierung von `GetServiceCapabilities`, `GetEndpointReference`, `GetWsdlUrl`, `GetNetworkDefaultGateway` sowie dynamischer Einbettung von Capabilities in `GetServices`.
  - **Full-URL & Relative HA2-Digest-Kandidaten**: Die Bridge synthetisiert bei HTTP Digest Authentication automatisch alle URL-Permutationen (relativer Pfad, Full-URL mit Host:Port, Full-URL ohne Port, HTTPS, RFC 2069 Fallback).
  - **Detaillierte Mismatch-Diagnose**: Erweiterte Protokollierung im Debug-Modus zur transparenten Identifikation abweichender Digest-Komponenten ohne Offenlegung von Klartext-Passwörtern.
- **Nabto Verbindungs-Robustheit & Crash-Beseitigung (Issue #25)**:
  - **Sofortiger Abbruch über `nabto_client_stop` (CGo-Treiber)**: Verhindert Thread-Deadlocks und eliminiert SIGSEGV-Containerabstürze (Exit Code 139) bei Verbindungs-Timeouts oder nicht erreichbaren Kameras.
  - **Socket-First Close (Pure-Go-Treiber)**: Sofortiges Schließen des physischen UDP-Sockets beendet blockierte Kernel-Reads in `< 1 ms`; DTLS-Schluss erfolgt geschützt mit Timeout in Hintergrund-Routinen.
  - **Entkopplung der CoAP Write-Locks & Unified Mutex**: Serialisierung von CoAP-, KeepAlive- und Media-Streams verhindert Deadlocks bei Reconnects.
  - **Supervisor Watchdog-Barriere (`safeCloseDriver`)**: Treiber-Schließvorgänge sind durch ein Hard-Timeout geschützt – der Supervisor-Loop friert auch bei transienten Netzwerkabbrüchen niemals ein.
  - **Präzise 401/403-Fehlerdiagnose**: Detaillierte Warnungen mit konkreten Handlungsanweisungen, falls die Kamera Zugriffsrechte für Medien-Tracks verweigert.
- **Netzwerk-Health-Check & Wi-Fi Wake-up (`pkg/netprobe`)**:
  - **Multi-Strategie-Netzwerkprober**: Vor jedem Verbindungsversuch im Supervisor-Backoff wird die Kamera gezielt via ICMP/Ping und Port-Probe geprüft.
  - **Wi-Fi Power-Save Wake-up**: Weckt das Funkmodul der Kamera aus dem IEEE 802.11 DTIM-Schlaf und frischt ARP-Caches im lokalen Netzwerk auf.
  - **Transparente Handlungsanweisungen**: Informative RTT-Logs bei Erreichbarkeit bzw. 3-Punkte-Checkliste im Log bei Nichterreichbarkeit der IP.
- **Dynamisches mDNS Wake-up & Key-Persistenz**:
  - **Dynamischer RFC 6762 mDNS Generator**: Generiert Queries für `<ProductID>-<DeviceID>.local` und `_nabto._udp.local` über Unicast und Multicast für beliebige Kameramodelle.
  - **Sofortige Key-Persistenz**: Neu generierte EC-Schlüssel (`/data/client.key`) werden im CGo-Treiber unmittelbar persistent gespeichert.
  - **Freigabe des Nabto Cloud-Rendezvous Fallbacks**: Bei restriktiven Netzwerken (Docker-NAT, AP-Isolation) verbindet die Bridge nahtlos über die Nabto-Basestation, standardmäßig mit priorisierter lokaler Direktverbindung.
- **SD-Karten Stall Recovery & Poison-Pill Schutz (Issue #39)**:
  - **Persistenter `.failed`-Marker**: Defekte Aufnahmen werden nach 2 Fehlversuchen dauerhaft markiert und in Folgezyklen übersprungen.
  - **Control-Plane Health Watchdog**: 3 aufeinanderfolgende Timeouts bei `get_event_list` lösen autonomen WebRTC-Session-Reset aus, um Kamera-Firmware-Deadlocks zu lösen.
  - **Adaptiver Chunk-Watchdog**: Karenzzeit für den ersten Video-Chunk auf 25s erhöht (10s für Folge-Chunks).
- **Pion WebRTC & DTLS Aktualisierungen**:
  - Aktualisierung auf `github.com/pion/webrtc/v4` v4.2.22 (4 MB TCP-Mux-Buffer, optimiertes SDP-Parsing, Browser-Interoperabilität, Leak-Fixes).
  - Aktualisierung auf `github.com/pion/dtls/v3` v3.1.10 (Handshake- und Zertifikatstyp-Fixes).
  - Aktualisierung auf `github.com/pion/rtcp` v1.2.18.

## 1.3.8

### 🎬 Lokaler Aufnahme-Cache, Snapshot-Generierung & Pure-Go Stabilität

- **Lokaler Aufnahme-Cache (`/data/recordings`) & FIFO-Housekeeping (Issue #30)**:
  - Automatischer Download neuer SD-Karten-Aufnahmen in den lokalen Bridge-Speicher (`cache_recordings`, Standard: 5 Aufnahmen).
  - Ringpuffer-Bereinigung: Älteste Aufnahmen und zugehörige Thumbnails werden automatisch bereinigt, sobald das konfigurierte Limit überschritten wird.
  - Automatisches Bereinigen unvollständiger oder korrupter Aufnahmen (`LoadExisting`) beim Bridge-Start.
- **Automatische Snapshot- & Thumbnail-Generierung**:
  - Zuverlässige Extraktion von 5s-Snapshots direkt aus heruntergeladenen MP4-Dateien mittels integriertem, statischem FFmpeg 7.1.
  - Temporäre Generierung mit explizitem MJPEG-Format (`-f mjpeg`) für Home Assistant Dashboards und Benachrichtigungen.
  - Thumbnail Self-Healing: Fehlende Thumbnails bereits gecachter Videos werden beim Start automatisch nachgeneriert.
- **Home Assistant Auto-Discovery & Dual MQTT Topic Pattern**:
  - Vollständige MQTT Auto-Discovery des Sensors `sensor.<deviceid>_letzte_sd_aufnahme`.
  - Saubere Trennung: `event/recording` (nicht-retained für Event-Automatisierungen) und `recording/latest` (retained für UI-Status & Dashboard-Karten).
  - Zeitstempel als Sensor-Zustand, vollständige Metadaten (Dateiname, Dauer, Größe, Snapshot-URL, Video-URL) als Sensor-Attribute.
- **Pure-Go Nabto Edge Treiber (`nabto_driver: pure`)**:
  - 100% native Go-Implementierung des Nabto Edge Client Stacks ohne CGO-Abhängigkeit.
  - Behebung des 15-Sekunden-Disconnects: `Stream.ReadMsg()` wartet passiv auf Signalisierungsereignisse ohne künstliche Timeout-Abbrüche (analog Nabto C-SDK).
  - Beseitigung von Chunk-Drops durch erweiterte Puffer (`chunkChan` mit 1024 Chunks) und strikte Flusskontrolle mit Drain.
  - Dateigrößen-Validierung gegen den Kamera-Index garantiert vollständige Video-Downloads.
- **Entrümplung der Log-Ausgaben**:
  - Periodische 2-Minuten-Abfragen der SD-Karte sowie Zwischentransfers auf `DEBUG` herabgestuft.
  - Absolut ruhiges Protokoll bei Leerlauf: Exakt **eine** informative Zeile pro neuer Aufnahme (`[INFO] [Recording Sync] 🆕 New recording cached: ...`).
- **Verbindungs-Resilienz & Performance**:
  - Exponentieller Supervisor-Reconnect-Backoff (15 s -> 30 s -> 60 s -> 120 s) verhindert Reconnect-Stürme nach Reboots.
  - Erhöhte WebRTC ICE Grace Period (20 s) schützt vor Verbindungsabbrüchen bei kurzzeitigem WLAN-Jitter oder Schreiblast auf der SD-Karte.
  - Zyklische SD-Karten-Abfrage kann bei Bedarf vollständig deaktiviert werden (`sdcard_sync_interval: 0`).

## 1.3.7

### 🔐 Authentifizierung, NVR-Kompatibilität (Synology) & Architektur-Schärfung

- **Flexibler Bridge-Zugriffsschutz (`bridge_user` & `bridge_pass`) (Issue #19)**:
  - Optionaler Benutzername- und Passwortschutz für RTSP-Streaming, ONVIF und Web-REST-API.
  - Klare Trennung zwischen Upstream-Kamera-Zugangsdaten (`camera_user`/`camera_password`) und Downstream-Client-Zugangsdaten (`bridge_user`/`bridge_pass`).
  - Bleiben die Felder unkonfiguriert, bleibt der Zugriff wie bisher abwärtskompatibel offen.
  - Sichere Handhabung: Passwörter werden niemals im Klartext geloggt.
- **Vollständige Synology Surveillance Station Kompatibilität (Issue #33)**:
  - **RFC 2617 HTTP Digest Authentication**: ONVIF Core Spec 5.1.2 konforme Digest-Authentifizierung für unverschlüsselte HTTP-Verbindungen mit `qop="auth"` und Nonce-Management.
  - **Triple-Authentication**: Nahtlose Koexistenz von HTTP Digest (Synology), HTTP Basic und WS-Security `UsernameToken` (`PasswordDigest` & `PasswordText`).
  - **gSOAP Schema-Konformität**: Schachtelung von `<tt:Security>` in `<tt:Extension>` zur Vermeidung von Parsing-Fehlern in gSOAP C++ Clients.
  - **Erweiterte Setup-Aktionen**: Implementierung von `GetUsers`, `GetScopes`, `GetNetworkProtocols` (HTTP/RTSP Port), `GetHostname`, `GetDNS`, `GetNTP`.
- **Apple Home / Scrypted Snapshot Erhalt**:
  - Dynamisches Keyframe-Grabbing direkt aus dem RTSP-Videostream – keine statischen Dummy-JPEG-Bilder.
- **Architektur & Go Clean Code**:
  - Trennung der Home Assistant REST-API in ein eigenes Modul (`pkg/onvif/api.go`), Verschlankung des ONVIF-Servers auf unter 300 Zeilen.
  - Zustandsloses, per HMAC-SHA256 kryptographisch abgesichertes `NonceManager` mit 4-Byte Zufallssalz gegen Replay-Angriffe.
  - Typsicherer `AuthStatus`-Enum und schema-bewusstes URI-Matching via `net/url`.
- **Dependency Update**:
  - Aktualisierung von `github.com/pion/webrtc/v4` auf Version `4.2.20`.

## 1.3.6

### 🚀 Architektur, Stabilität & Performance
- **Moderne, modulare Architektur**:
  - Vollständig entkoppelte Treiber- und Diensteschichten (`driver`, `app`, `supervisor`, `mqtt`, `webrtc`) für höchste Stabilität und Ausfallsicherheit im 24/7-Dauerbetrieb.
  - Einheitliche Treiber-Schnittstelle für Steinel L 625 CAM SC und Steinel L 620 CAM / XLED CAM 1.
- **Spürbare Performance- & Speicher-Optimierung**:
  - Deutlich reduzierter Speicher- und CPU-Bedarf durch Puffer-Wiederverwendung im RTSP-Stream, Audio-Transcoder (AAC) und Pure-Go Nabto-Netzwerkstack.
  - Minimierte Garbage-Collection-Last – ideal für ressourcenschwächere Plattformen (z. B. Raspberry Pi, Home Assistant Green/Yellow).
- **Strukturiertes Enterprise-Logging (`log_level`)**:
  - Neues, modernes Logging-System mit konfigurierbaren Leveln (`trace`, `debug`, `info`, `warning`, `error`) direkt über die Add-on-Einstellungen.
  - Detaillierte Diagnose ohne Leistungsverlust und ohne Müll im normalen Betriebsprotokoll.
- **Optimierte Home Assistant & MQTT-Integration**:
  - Entkoppeltes MQTT-Subsystem mit robusterer Auto-Discovery aller Entitäten (Licht, Nachtlicht, Dämmerungsschwelle, Bewegung, Sirene, SD-Aufnahmen).
  - Isolierte Ereignisverarbeitung ohne Blockaden oder gegenseitige Beeinflussung von Diensten.
- **Harmonisierter SD-Karten- & Storage-Abruf**:
  - Einheitliche Fehlerbehandlung und saubere Bereitstellung von Videoaufnahmen ohne Schnittstellen-Timeouts.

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

## 1.3.2

### 🚀 Neuerungen & Verbesserungen
- **CGo (`libnabto_client.so`) als empfohlener Standard-Treiber**:
  - `nabto_driver: "cgo"` ist nun der standardmäßig aktive Treiber für die Steinel L 625 CAM SC.
  - Verbindungsaufbau und WebRTC-Signaling erfolgen zuverlässig und extrem schnell (< 1 Sekunde).
  - Der native Pure-Go Treiber bleibt als experimentelle Option (`pure`) verfügbar.
- **Transparente Treiber-Auswahl**:
  - Konfigurierbar über die Add-on Optionen (`nabto_driver: "cgo" | "pure"`).

### 🐛 Fehlerbehebungen & Stabilität
- **Signaling-Hang Absicherung & Timeout-Watchdogs**:
  - `Connect()` (30s), `GetSignalingPort()` (15s) und `OpenSignalingStream()` (15s) sind im Supervisor mit strikten Timeout-Watchdogs geschützt, wodurch ein stilles Hängenbleiben des Daemons ausgeschlossen ist.
  - Prominente Fehlerausgabe und Handlungsanweisung im Log bei Problemen im Pure-Go Modus.
- **Kamera-Socket Deadlock-Prävention**:
  - Bei Abbruch oder Timeout wird die DTLS-Session sauber via `close_notify` Alert beendet und der UDP-Socket non-blocking geschlossen, sodass der Port 5592 auf dem Steinel-SoC nicht mehr blockiert verharrt.
  - Thread-sichere DTLS-Schreibvorgänge (`writeDTLS`) verhindern Race-Conditions.
  - `CoAPClient.Close()` bricht wartende CoAP-Anfragen sofort ab.
  - RFC 7252 konforme CoAP-Optionen-Sortierung.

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

## 1.0.2

- 📢 **Fix Home Assistant Sirenen-Steuerung**: Unterstützung von JSON-Payloads (`{"state":"ON"}`, `{"state":"ON","volume_level":0.8,"duration":2}`) auf dem MQTT-Topic `siren/set` für zuverlässiges Auslösen des Alarms und sofortige Zustandsrückmeldung auf `siren/state`.
- 🧹 **Bereinigung Dämmerungsschwelle**: Entfernen des irreführenden statischen Sensors `sensor.lux` (*„Umgebungshelligkeit“*). Vollständiges Mapping der Kamera-Schaltschwelle auf den konfigurierbaren Slider `number.lux_threshold` (*„Dämmerungsschwelle“*, 2 – 1000 lx) mit bidirektionaler Zustandsrückmeldung.
- 🗂️ **Strukturierte Home Assistant Dashboard-Kategorien**: Einstellungsregler (`lux_threshold`, `pir_sensitivity`, `duration`, `lowlight`, `resolution`) in die Kategorie **„Konfiguration“** verschoben; `pir_status` als **„Diagnose“** deklariert.
- 🧹 **Bereinigung Bewegungssensor**: Entfernen der unversorgten Entität `binary_sensor.motion` zur Vermeidung des Status *„Unbekannt“*.
- 🚨 **Echtzeit-Überwachung DataChannel**: Automatische Erkennung und Protokollierung eingehender Alarm- oder Bewegungs-Events über den lokalen WebRTC-DataChannel.

## 1.0.1

- ⚡ **Native CGo Cross-Compilation**: Optimiertes Multi-Arch Docker-Build mit nativem Debian-Cross-Compiler (`aarch64-linux-gnu-gcc`) zur Beschleunigung des GitHub Actions Builds von ~9 Minuten auf unter 1 Minute (ohne langsame QEMU-Emulation).
- 📦 **Kanonischer Go-Modulpfad (`pkg.go.dev`)**: Offizieller GitHub-Modulpfad `github.com/Afrouper/steinel-cam-bridge` zur Aktivierung der automatischen Dokumentations- und Paket-Indexierung auf [pkg.go.dev](https://pkg.go.dev/github.com/Afrouper/steinel-cam-bridge).
- 🐹 **Go 1.27.0 Upgrade**: Aktualisierung der Go-Toolchain, Abhängigkeiten und GitHub Actions Test-Pipelines auf Go 1.27.0.
- 🏷️ **Automatisches Pre-Release Handling**: Differenzierte Release-Automatisierung für Beta- vs. Stable-Versionen.

## 1.0.0

- 🔊 **2-Wege-Audio (Gegensprechen)**: Volle Unterstützung für Gegensprechen aus Apple Home & Scrypted direkt auf den Lautsprecher der Steinel-Kamera via RTSP TCP-Interleaved Backchannel.
- 🎯 **Frontdoor-Audio Binding**: Native WebRTC-Bindung (`sendrecv`) an den Kamera-Transceiver `frontdoor-audio` mit `Status: OK` Signalisierungsbestätigung.
- ⏱️ **20ms Frame-Chunking**: Automatische Zerlegung von Audio-Bursts in exakte 20-ms-Frames (160 Bytes @ 8 kHz PCMU) für den internen DSP-Audio-Puffer der Kamera.
- 🔄 **Dynamisches & kollisionsfreies Pairing**: Eindeutige Registrierung als `steinel-bridge-<id>` mit automatischer `409 Conflict`-Auflösung und Retry-Loop.
- 🛡️ **Selbstheilung bei 401**: Automatische Erkennung und Bereinigung ungültiger Schlüsseldateien bei `401 Unauthorized` mit QR-Code-Prüfung.
- 🧹 **Ruhiges Logging**: Minimales Logging im Normalbetrieb (`debug: false`), detaillierte Diagnose bei `debug: true`.
- 🏠 **Home Assistant Integration**: Vollständiges MQTT Auto-Discovery aller Licht- und Sensor-Entitäten (`number`, `select`, `sensor`, `binary_sensor`, `siren`).
- 🗄️ **SD-Karten REST API**: Schneller 1:1 Zugriff auf Video-Ereignisse, Snapshots und MP4-Downloads mit Hardware-Überlastungsschutz.

## 0.10.3

- 🐛 **Stabilitäts-Fix**: Behebung möglicher Nil-Pointer Panics beim Beenden von RTSP-Sessions und sauberes Schließen von Hintergrund-Goroutinen.

## 0.10.2

- 💡 **Home Assistant MQTT**: Helligkeitssteuerung für Hauptlicht und Grundlicht auf standardisierte `number`-Entitäten optimiert.
- 🧹 **Throttled Logging**: Gedrosseltes Logging bei Verbindungsabbrüchen.

## 0.10.1

- 🔒 **Sicherheits-Fix**: Berechtigungs- und Pfadkorrekturen für das Google Distroless Runtime-Image.
- ⚠️ **Konfigurationsvalidierung**: Pflichtprüfung der Kamera-IP-Adresse beim Start.

## 0.10.0

- 🚀 **Nativer Go-Launcher**: 100 % autarkes Single-Binary mit automatischem Nabto SDK-Download ohne externe Paketabhängigkeiten.
- 📦 **Google Distroless**: Minimales und gehärtetes Container-Image (Größe auf ca. 56 MB reduziert).

## 0.9.9

- 📡 **MQTT Auto-Discovery**: Automatische Erkennung des Home Assistant Mosquitto MQTT-Brokers über die Supervisor API.

## 0.9.2

- 🗄️ **SD-Karten REST API**: Direkte 1:1 REST-API (Port 8000) für Ereignislisten, Snapshots und Video-Downloads mit Hardware-Überlastungsschutz.
