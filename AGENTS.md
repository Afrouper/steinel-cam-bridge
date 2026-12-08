# Steinel CAM Bridge — Entwickler- & Agenten-Leitfaden

Dieses Dokument beschreibt die Codebase-Architektur, Designentscheidungen, Protokollabläufe und verbindliche Richtlinien für Entwickler und KI-Agenten im Repository `steinel-cam-bridge`.

---

## 1. High-Level Architektur

Die **Steinel CAM Bridge** ist ein hochperformanter, 100 % autarker Go-Daemon, der Steinel Außenleuchten (**L 625 CAM SC**, **L 620 CAM**, **XLED CAM 1/2**, **Spot CAM**) in standardkonforme **ONVIF Profile S/T/G Kameras** mit **RTSP-Streaming**, **2-Wege-Audio (Gegensprechen)**, **lokalem MicroSD-Speicherabruf** und **MQTT Home Assistant Auto-Discovery** wandelt – zur nahtlosen Integration in **Scrypted / Apple HomeKit Secure Video (HKSV)**, **Home Assistant**, **Synology Surveillance Station**, **Frigate** und weitere NVR-Systeme.

### Unterstützte Kameratypen & Protokoll-Treiber

1. **Steinel L 625 CAM SC (Nabto Edge Driver)**:
   - mDNS Wake-Up (UDP 5353 / 5592)
   - CGo Wrapper um offizielles Nabto Edge Client SDK (`pkg/nabto`, Standard & empfohlen)
   - Nativer Pure-Go Nabto Edge P2P Direct Tunnel (`pkg/nabtopure`, experimentell)
   - CoAP Signaling (`/p2p/webrtc-info` & `/webrtc/tracks`)
   - WebRTC DTLS/SRTP Media (Pion WebRTC v4) + DataChannel `test` (MCU-Frames & SD-Karten Chunks)
2. **Steinel L 620 CAM / XLED CAM 1 (Xiongmai Sofia Driver)**:
   - Xiongmai Sofia Binärprotokoll auf TCP-Port `34567` (Login via MD5 oder RSA `DVRIP-Xm030`, MCU-Lichtsteuerung, Alarme, SD-Karten-Indexierung & Chunk-Download)
   - Direktes natives H.264/H.265 Video-Streaming (`OPMonitor` MsgID 1410 / 1412) über Port `34567` (vollständig unabhängig von internem RTSP-Port 554, mit automatischer Codec-Erkennung am I-Frame)
   - Ressourcenschonendes On-Demand-Streaming bei aktiven RTSP-Zuschauern (mit 15s Standby-Cooldown)
   - 2-Wege-Audio Backchannel via Xiongmai Talk-Protokoll mit automatischer PCMU $\leftrightarrow$ PCMA Transkodierung

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                       Steinel Kamera / Außenleuchte                         │
│  ├─ L 625 CAM SC: Nabto Edge P2P (UDP 5592) + WebRTC (H.264/PCMU) + DC      │
│  └─ L 620 CAM / XLED: Xiongmai Sofia (Port 34567 Video/Control) + XM-Talk   │
└──────────────────────────────────────┬──────────────────────────────────────┘
                                       │ Auto-Detection via Port 34567 Probe
                                       ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                       Steinel Bridge Daemon (Go)                            │
│  ├─ cmd/launcher: Autarker CGo-freier SDK-Downloader & Bootstrap-Starter    │
│  ├─ cmd/steinel-bridge: Schlanker Daemon-Einstiegspunkt (64 Zeilen)         │
│  ├─ pkg/config: Validierter Parser für CLI-Flags, Env & HA-Optionen        │
│  ├─ pkg/app: Subsystem-Initialisierung & Dependency Injection               │
│  ├─ pkg/supervisor: Autonomer Überwachungs-, Watchdog- & Reconnect-Lifecycle│
│  ├─ pkg/driver: Polymorphes CameraDriver-Interface (L625 & L620 Treiber)   │
│  ├─ pkg/nabto: CGo-Treiber & dynamische Driver-Registry nach Go-Standard    │
│  ├─ pkg/nabtopure: Nativer Pure-Go Nabto Client mit sync.Pool Buffer-Pooling │
│  ├─ pkg/webrtc: Modularisierte WebRTC Engine (Signaling, Media, Backchannel) │
│  ├─ pkg/xiongmai: Sofia Protokoll, RTSP-Ingest, MCU & Talk (L 620)          │
│  ├─ pkg/storage: SD-Karten RecordingProvider, Error-Harmonisierung & Syncer │
│  ├─ pkg/audio: G.711u Decoder, Resampler & AAC-LC Transcoder mit Puffer-Opt │
│  ├─ pkg/rtsp: gortsplib v4 Server, Profile T Backchannel & Zero-Alloc Interc│
│  ├─ pkg/onvif: WS-Discovery (UDP 3702), Profile S/T/G (Media, Events, DevIO)│
│  ├─ pkg/mqtt: Modularisierter HA Auto-Discovery Client (EventBus DI)        │
│  ├─ pkg/events: Instanziierter Thread-sicherer Pub/Sub Event-Bus            │
│  ├─ pkg/mcu: 18-Byte UART Hex Parser & Command Builder                      │
│  └─ pkg/logger: Zentrales hierarchisches log/slog Logging (Trace bis Error) │
└───────────────────────┬───────────────────────────────┬─────────────────────┘
                        │ RTSP (:8554) & ONVIF (:8000)   │ MQTT (:1883)
                        ▼                               ▼
┌──────────────────────────────────────┐ ┌────────────────────────────────────┐
│ Scrypted / HomeKit HKSV / NVR        │ │ Home Assistant (Auto-Discovery)    │
│ (1080p, 2-Way Audio, Profile G, Snap)│ │ (Licht, Dimmer, Dämmerung, Sirene) │
└──────────────────────────────────────┘ └────────────────────────────────────┘
```

---

## 2. Paketstruktur & Modul-Verantwortlichkeiten

- **`cmd/launcher/`**:
  - `main.go`: Autarker, minimaler Go-Bootstrap-Launcher (`CGO_ENABLED=0`). Dient als Fallback-Downloader für die proprietäre `libnabto_client.so`, falls der CGo-Treiber über `USE_CGO_NABTO=true` aktiviert wird.

- **`cmd/steinel-bridge/`**:
  - `main.go`: Schlanker, deklarativer Programmeinstieg (64 Zeilen). Parst Konfiguration via `pkg/config`, initialisiert den Überwachungs-Lifecycle via `pkg/supervisor` und startet die Anwendung via `pkg/app`.

- **`pkg/config/`** *(Neu in Milestone 2 & Multi-Camera)*:
  - `config.go`: Zentrales, validiertes Konfigurationsobjekt (`Config`) mit nativer Multi-Kamera-Unterstützung (`Cameras []CameraConfig`) und 100 % Abwärtskompatibilität (synthetisiert bei Ein-Kamera-Setups automatisch eine kanonische Kamera).
  - Strenge Präzedenz:
    1. CLI-Flags (`-ip`, `-mac`, `-name`, `-type`, `-user`, `-pass`, `-bridge-user`, `-bridge-pass`, `-cache-recordings`, `-cache-dir`, `-qr`, `-key`, `-port`, `-path`, `-res`, `-audio-codec`, `-onvif`, `-reset-pairing`, `-mqtt-broker`, `-sync-interval`, `-sdcard-rate-limit`, `-log-level`, `-config`, etc.)
    2. Umgebungsvariablen (`CAMERA_IP`, `CAMERA_MAC`, `CAMERA_TYPE`, `CAMERA_USER`, `CAMERA_PASSWORD`, `BRIDGE_USER`, `BRIDGE_PASS`, `CACHE_RECORDINGS`, `CACHE_DIR`, `QR_CODE`, `KEY_PATH`, `RESOLUTION`, `AUDIO_CODEC`, `RTSP_PORT`, `ONVIF_PORT`, `MQTT_BROKER`, `SDCARD_SYNC_INTERVAL`, `SDCARD_DOWNLOAD_RATE_LIMIT_KBPS`, `INSTANT_START`, `HOLD_LAST_FRAME_SECONDS`, `DEVICE_INFO_INTERVAL_MINUTES`, `DEBUG_API`, `USE_CGO_NABTO`, `LOG_LEVEL`, `LOG_FORMAT`, etc.)
    3. Home Assistant Add-on Konfigurationsdatei (`/data/options.json` inkl. `cameras: [...]`, `camera_mac`, `sdcard_download_rate_limit_kbps` & Home Assistant Supervisor MQTT Auto-Discovery API via `X-Supervisor-Token`)
    4. Sichere Standardwerte (z. B. `cache_recordings: 5` für die letzten 5 Aufnahmen im lokalen Speicher, `sdcard_download_rate_limit_kbps: 400` für 400 KB/s sanftes Hintergrund-Rate-Limiting bei Livestreams, `DefaultCameraMAC: 00:0C:43:00:01:02` für 100 % abwärtskompatible Home Assistant ONVIF Unique IDs; automatisierte deterministische MAC-Ableitung für Multi-Cam-Instanzen via `DeriveMAC`).
  - `probe.go`: Führt bei `camera_type: "auto"` einen schnellen Non-Blocking TCP-Probe auf Port `34567` durch, um pro Kamera automatisch zwischen `L 620 CAM` (Xiongmai Sofia) und `L 625 CAM SC` (Nabto Edge) zu unterscheiden.

- **`pkg/supervisor/`** *(Neu in Milestone 2)*:
  - `supervisor.go`: Robuster, autonomer Überwachungs- und Reconnect-Lifecycle.
  - Verwaltet Driver-Neustarts bei Verbindungsabbrüchen, Timeouts oder Kamera-Reboots.
  - Guarded Goroutine-Draining (max. 3s) stellt sicher, dass zu jedem Zeitpunkt maximal eine Verbindungsinstanz aktiv ist und Sockets sauber freigegeben werden.
  - Hält definierte Cooldown-Phasen ein (15s Retry-Cooldown, 30s Kamera-Reboot-Cooldown).

- **`pkg/app/`** *(Neu in Milestone 2 & Multi-Camera)*:
  - `app.go`: Subsystem-Orchestrierung, Multi-Kamera-Lifecycle und saubere Dependency Injection.
  - Instanziiert für jede konfigurierte Kamera einen isolierten `events.Bus`, eigenen `BridgeManager`, eigene Speichercaches und autonome Supervisors (parallele Ausführung in Goroutines).
  - Bindet alle Kameras an den gemeinsamen `rtsp.Server` (über getrennte Pfade) und den gemeinsamen `onvif.Server` (über getrennte ONVIF-Kanäle).
  - Fängt Betriebssystem-Signale (`SIGINT`, `SIGTERM`) für unterbrechungsfreien Graceful Shutdown ab.

- **`pkg/driver/`** *(Neu in Milestone 3)*:
  - `driver.go`: Einheitliches polymorphes `CameraDriver`-Interface (`Run`, `Close`, `GetStatus`, `SetLight`, `TriggerAlarm`, etc.).
  - `l625.go`: Kapselt den autonomen Nabto Edge P2P Lifecycle (mDNS, CoAP, WebRTC-Ingest, MCU-Telemetrie und Watchdog-Handling). Enthält adaptiven exponentiellen Reconnect-Backoff (`CalculateBackoff`: 15s -> 30s -> 60s -> 120s -> 240s max), um Reconnect-Stürme nach Kamera-Reboots zu verhindern.
  - `l620.go`: Kapselt Sofia NetIP TCP-Ingest (natives OPMonitor 1410/1412 Streaming & On-Demand Lifecycle mit RTSP-Fallback), MCU-Statusabfrage, Alarme und Keepalive-Worker.
  - `factory.go`: Dynamische Treiber-Instanziierung über `driver.New(...)` ohne globale Zustände.

- **`pkg/logger/`**:
  - Zentrales, hierarchisches Logging-Framework auf Basis von Go Standardbibliothek `log/slog` (0 externe Abhängigkeiten).
  - Unterstützt Level: `Trace` (-8, Steuersignale), `Debug` (-4), `Info` (0, Standard), `Warn` (4), `Error` (8).
  - Formatierung wahlweise `console` (menschenlesbar mit Zeitstempel & Komponenten-Tag `[Component]`) oder `json`.
  - `logger.FormatBinary`: Hex-Dump für binäre Steuerpakete (MCU-Frames, Sofia-Pakete).
  - Eiserne Restriktion: Reines Durchschleifen von Mediadaten (H.264 NAL-Units, SD-Karten MP4-Videochunks) wird niemals im Log ausgegeben.

- **`pkg/nabto/`**:
  - `registry.go`: Zentrales Nabto Driver Registry & Factory-Pattern nach Go `database/sql`-Standard (`nabto.Register`, `nabto.New`, `nabto.ResolveDriverType`).
  - `client.go`: CGo-Bindings für das offizielle Nabto Edge Client SDK (`nabto_client.h`) als Standard-Treiber (`//go:build cgo`).
  - `stub.go`: Graceful Fallback Stub für reine CGo-freie Builds.
  - `interface.go`: Gemeinsame Treiber-Interfaces (`Driver`, `StreamDriver`).
  - `qr.go`: Parst Zugangsdaten (`did`, `pid`, `sct`, `pairPwd`) aus dem QR-Code-String der Steinel App.

- **`pkg/nabtopure/`**:
  - `client.go`: 100 % nativer Pure-Go Nabto Edge Client. Verwaltet ECC-Schlüssel (NIST P-256), DTLS 1.2 Handshake via Pion DTLS, KeepAlive-Ping (5s) und 18-Byte Echo (`0x04 0x02` + Nonce) für unterbrechungsfreien Dauerbetrieb.
  - `coap.go`: Integrierter CoAP Client für Nabto Edge Endpunkte (`/p2p/webrtc-info` für Signaling-Port, `/iam/pairing` für Device/Product-ID Extraktion, `/webrtc/tracks` für Track-Aktivierung).
  - `stream.go`: Nabto Stream Transport mit SYN/ACK Handshake, Segmentgrößen-Aushandlung und `sync.Pool`-Pufferung (`streamBufPool`) für SYN/ACK-Pakete.
  - `packet_conn.go`: Paket-Demultiplexer und Framer mit `sync.Pool` (`udpBufPool`, 2048 Bytes) für Zero-Allocation UDP-Framing (**0 B/op, 0 allocs/op**).

- **`pkg/webrtc/`**:
  - Detailspezifikation & Byte-Layout (L 625): Siehe [`AGENTS_L625.md`](file:///Users/christian/dev/git/steinel-cam-bridge/AGENTS_L625.md).
  - Modularisiert in vier fokussierte Subsysteme:
    - `signaling.go`: TURN-Exchange, Vanilla-ICE Gathering, SDP Offer/Answer Negotiation & Sanitization; 20-Sekunden ICE Grace Period für robuste Erholung bei transienten WLAN-Schwankungen oder Kamera-CPU-Spitzen.
    - `media.go`: H.264 Video-Ingest, Audio-Ingest & AAC-Transcoder, 6s Silence-Watchdog & PLI-Burst/Intervallschleife.
    - `backchannel.go`: Zwei-Wege-Audio (Kamera-Lautsprecher) mit 160-Byte G.711u Frame-Chunking und SSRC/Timestamp-Management.
    - `mcu_dispatch.go`: DataChannel Message Handler, JSON-RPC Commands, Hex-MCU-Befehle, 30s Status-Polling und 10s PIR/Motion-Reset Timer. Antworten auf eigene Befehle (`resp`) gelten nicht als Bewegung.
  - `camera_info.go`: Fragt `get_device_info` einmal beim Session-Start ab (optional wiederholt über `device_info_interval_minutes`) und übernimmt WLAN-Signal, SD-Karten-Belegung und Firmware-Version in den Gerätestatus. Nicht im Minutentakt abfragen: Die L 625 friert nach rund 328 `get_device_info`-Aufrufen seit ihrem letzten Neustart ein.
  - `camera_settings.go`: Übernimmt aus derselben Antwort Zeitstempel-Einblendung, Lautstärke und Erkennungsmodus und setzt Zeitstempel-Position (`set_time_setting`, `action: "OSD"`), Lautsprecher-Lautstärke (`set_volume_setting`) und Erkennungsmodus (`set_detect_setting`, `action: "mode"`).
  - `camera_detection.go`: Liest `get_detect_data` und `get_record_setting` (einmal pro Minute) und setzt Erkennungsrahmen (`draw_frame`), Personen-Empfindlichkeit (`ai_person`), SD-Aufnahmemodus (`set_record_setting`) sowie die MCU-Einstellung „Licht bei Bildänderung“ (`5A 02 02`).
  - `camera_maintenance.go`: Firmware-Update von Kamera und Leuchten-MCU. Ausgelöst wird nur, wenn die Kamera selbst ein Update meldet (`update_avaiable` bzw. `mcu_update_avaiable` in `get_device_info`).
  - `resolution_guard.go`: Prüft je Session, ob die Kamera die angeforderte Auflösung wirklich liefert (Bildgröße aus dem SPS des RTSP-Streams), fordert sie bei Abweichung erneut an und meldet über den Event-Bus den Istwert statt des Wunschwerts.
  - `debug_command.go`: `Bridge.DebugCommand` schickt einen einzelnen JSON-Befehl über den DataChannel und sammelt die Antworten der Kamera ein (Single-Flight, Timeout, periodische `tran_ctl`-Telemetrie wird ausgefiltert, außer der Befehl selbst ist `tran_ctl`). Jede Antwort läuft vor der Rückgabe durch `pkg/redact`. Grundlage der optionalen Diagnose-Schnittstelle (`DEBUG_API`).
  - `sdcard.go`: Verwaltet das Auslesen der internen SD-Karte (`get_event_list`, `get_event_video`) mit striktem Single-Flight Mutex (`eventListQueryMu`) zur Verhinderung von Response-Channel-Kollisionen bei parallelen Abfragen, Entkopplung von SD-Timeouts und Live-Video-Streaming (verhindert Session-Abbrüche bei gesundem Videofluss), Client-Abbruchüberwachung und 15s Watchdog.

- **`pkg/xiongmai/`**:
  - Detailspezifikation & Byte-Layout: Siehe [`AGENTS_L620.md`](file:///Users/christian/dev/git/steinel-cam-bridge/AGENTS_L620.md).
  - `client_demux.go`: Entkoppelter `controlDemux`-Hintergrund-Reader für den primären Sofia-Steuerkanal (TCP-Port `34567`) mit `Sequence`-/MsgID-Zuordnung zur Trennung synchroner Befehlsantworten von Live-Pushes (`1582`-MCU-Telemetrie, `1500`-Bewegungsalarme).
  - `driver.go`: Orchestriert Sofia-Verbindung, autonomer Sofia Reconnect-Supervisor (`superviseSofiaLoop`), natives Sofia Video-Streaming (`sofia_stream.go`) mit automatischer Stream-Wiederherstellung und Laufzeit-Fallback auf RTSP-Ingest (`rtsp_ingest.go`), MCU-Synchronisation, SD-Karten-Verwaltung und Talk-Backchannel.
  - `sofia_stream.go`: Verwaltet den TCP-Medien-Lifecycle für natives H.264/H.265 Video-Streaming über das Sofia/NetIP-Protokoll (MsgID 1410/1412) mit On-Demand-Aktivierung bei aktiven RTSP-Zuschauern, serialisiertem Start/Stop-Teardown (`opMu`, `OPMonitor Stop` bei unerwartetem Socket-Ende), `Ret`-Validierung beim Stream-Start sowie GOP-sicherem Video-Silence- und Keyframe-Watchdog (15 s / 30 s).
  - `sofia_demux.go`: Übernimmt DVRIP-Framing-Resynchronisation, Record-Demuxing (I-Frames `00 00 01 FC`, P-Frames `00 00 01 FD`, 2-MB-Pufferschutz) und automatische Codec-Umschaltung am I-Frame. Trennt strikt zwischen Audio-Frames (`0xFA` / `MarkerAudio`) und Encoder-/Sync-Metadaten (`0xF9` / `MarkerMeta`), verwirft `0xF9`-Pakete gegen Audio-Knackgeräusche (Issue #74) und erzeugt jitterfreie monotone 8-kHz PCMU-Timestamps.
  - `sofia_video.go`: Kapselt Codec-Erkennung am I-Frame (`detectSofiaVideoCodec` anhand der Annex-B NAL-Header inkl. Layer-/Temporal-ID-Bitmaske mit Codec-Byte-Fallback), NAL-Filterung, Vorab-Publizierung der Out-of-Band-Parameter (SPS/PPS bzw. VPS/SPS/PPS vor `SetVideoCodec`) und RTP-Paketierung für H.264 (RFC 6184) und H.265 (RFC 7798 inkl. Temporal-ID-Korrektur in Aggregationspaketen) hinter dem `videoPacketizer`-Interface.
  - `rtsp_ingest.go`: Nimmt den nativen H.264- oder H.265-RTSP-Stream (H.264 bevorzugt) sowie G.711/AAC-Audio der L 620 entgegen, schaltet den lokalen RTSP-Ausgang bei H.265 automatisch über `SetVideoCodec` und `SetH265Parameters` um (inkl. In-Band-Parameterextraktion aus RTP bei fehlenden SDP-Parametern) und nutzt die kanonische Pfad-Reihenfolge (ohne `?real_stream` an Position 1 gegen Kamera-Pufferüberläufe), Port-554-Short-Circuit mit exponentiellem Backoff, Zero-Packet-Watchdog (5s) und Silence-Watchdog (15s).
  - `mcu.go`: ASCII-Frame Parser (`B...U`) & Command Builder für L 620 Licht-, Dämmerungs- und Sensorkommandos via OPTrans RS232 unter Nutzung der zentralen Dämmerungstabelle in `pkg/mcu/lux.go`.
  - `sofia_download.go`: Autarker High-Speed Download von SD-Karten-Aufnahmen über das Sofia Playback-Protokoll (`OPPlayBack` 1424/1420), versendet `DownloadStart` verschlüsselt über den primären Kontrollsocket, unterstützt `MsgPlayClaimData` (1426), filtert Audio (`0xFA`) und Metadaten (`0xF9`) aus und muxiert verlustfrei in MP4. Unterstützt konfigurierbares Rate Limiting (`ThrottledReader`, Standard: 400 KB/s) via TCP Flow Control zum Schutz von Kamera-SoC und Livestream sowie dynamische Timeouts.
  - `sdcard.go`: Xiongmai SD-Karten Dateisystemabfrage (`OPFileQuery`) und Integration in den gemeinsamen `RecordingProvider` mit konfigurierbarem Rate-Limit.
  - `talk.go`: Rückkanal-Audiokommunikation über das Xiongmai Talk-Protokoll (MsgID 1434/1432, nativer G.711 A-law / PCMA Kamera-DAC) mit dynamischer Audio-Aushandlung (`MsgTalkClaimV2Req`), automatischer PCMU $\leftrightarrow$ PCMA Transkodierung und thread-sicherem Audio-Framing.

- **`pkg/storage/`**:
  - `storage.go`: Definiert das gemeinsame Interface `RecordingProvider`, Metadatenstrukturen (`RecordingItem`, `RecordingListResponse`) und kanonische Speicherfehler (`ErrStorageBusy`, `ErrStorageTimeout`, `ErrFeatureDisabled`).
  - `limiter.go`: `ThrottledReader` auf Basis von Token-Bucket-Algorithmus (`golang.org/x/time/rate`) zur Bandbreitenbegrenzung von Datenströmen über TCP mit Slicing gegen Burst-Limit-Überschreitungen und Context-Unterstützung.
  - `extractor.go`: Modulare Abstraktion `FrameExtractor` zur Video-Einzelbild-Extraktion mit `FFmpegExtractor` (extrahiert 5-Sekunden-Keyframe als 640px JPEG mit Fallback-Kette bei kurzen Videos; statisches Multi-Arch FFmpeg im Distroless-Container).
  - `cache.go`: Persistenter On-Disk Speicher (`RecordingCache`) in `/data/recordings`. Speichert `<id>.mp4`, `<id>.jpg` und `<id>.json` mit atomaren Schreibvorgängen (`.tmp`), Thread-sicherer In-Memory-Indexierung und automatischem FIFO-Housekeeping (älteste Aufnahmen werden bereinigt, wenn `cache_recordings` überschritten wird).
  - `cached_provider.go`: `CachedRecordingProvider` nach dem Go-Decorator-Pattern. Beantwortet Abfragen für REST-API und ONVIF Profile G standardmäßig direkt aus dem lokalen Cache (0 ms Latenz, keine Belastung der Kamera-CPU). Sortiert Aufnahmen modellübergreifend deterministisch absteigend nach `StartTime` (neueste zuerst). Enthält Fast-Fail-Schutz, der die Schleife bei Kamerafehlern sofort stoppt, sowie dynamische Download-Timeouts für gedrosselte Übertragungen.
  - `syncer.go`: Hintergrund-Syncer (`RecordingSyncer`), der neue SD-Karten-Aufnahmen periodisch oder bei Bewegungstriggern (mit 35s Pufferzeit gegen I/O-Kollisionen während der 30s-Aufnahme) in den Cache lädt. Führt Downloads auch bei aktiven Livestreams (`isStreamActive() == true`) geschützt durch Rate Limiting (L 620) bzw. nach Ablauf der Schreibpause (L 625) durch, um stets aktuelle Thumbnails bereitzustellen. Drosselt das periodische Routine-Polling während 24/7-Streams auf 5 Minuten zur Entlastung der Kamera. Erkennt zur Laufzeit neue Aufnahmen (`!isInitial`) und feuert modellunabhängig einen echten Bewegungsalarm (`camBus.SetMotion(true)` mit 10s Auto-Reset) an ONVIF PullPoint und MQTT.

- **`pkg/audio/`**:
  - `g711.go`: ITU-T G.711 µ-law & A-law Decoder (`DecodePCMU` & `DecodePCMA`, 8-Bit $\rightarrow$ 16-Bit Linear PCM) sowie bidirektionale Transkodierung (`TranscodePCMUToPCMA`, `TranscodePCMAToPCMU`).
  - `resample.go`: Polyphase- / Interpolations-Resampler (8 kHz $\rightarrow$ 16 kHz / 32 kHz).
  - `transcoder.go`: Echtzeit-Audiotranscoder (`ProcessPCMU` & `ProcessPCMA`) mit wiederverwendbarem `pcmReader bytes.Reader` via `Reset()` und Puffer-Kompaktierung gegen Speicherfragmentierung.
  - `internal/aac`: Instanz-isolierter nativer VisualOn AAC-Encoder (`pkg/audio/internal/aac`) für thread-sicheres Multi-Kamera-Transcoding ohne globale Zustände.

- **`pkg/rtsp/`**:
  - `server.go`: RTSP-Server auf Basis von `github.com/bluenviron/gortsplib/v4`. Multi-Stream-Routing über einen gemeinsamen Port (`:8554`) mit dynamischer Stream-Registrierung (`RegisterStream`), Profil T Audio Backchannel mit Single-Talker-Lock (exklusive Session-Belegung des Mikrofons pro Stream-Pfad), akkurates `ActiveClients()`-Tracking (Inkrement ausschließlich bei `PLAY`, dekrementiert nur bei registrierten Spielern) sowie integrierte Digest (MD5/SHA256) & Basic Authentifizierung mit bidirektionaler Session-Connection-Vererbung gegen Reconnect-Abbrüche (`wrong response on SETUP`).
  - `stream.go`: Kapselt H.264/H.265 Video- und AAC/PCMU Audio-Tracks, RTP-Encoder und Session-Client-Tracking pro Stream-Pfad. Definiert das gemeinsame Interface `MediaStream`, das von einzelnen Streams (`*Stream`) und vom Server (`*Server`) implementiert wird. Schaltet den angekündigten Videotrack über `SetVideoCodec` dynamisch zwischen H.264 und H.265 um, speichert SDP-Parameter in `SetH264Parameters` und `SetH265Parameters` defensiv per `bytes.Clone` zwischen (sodass `SetVideoCodec` neue Streams sofort mit vollständigem SDP ankündigt) und nutzt die gemeinsame `videoPipe` (inkl. `pkg/h265x`) für H.264 und H.265.
  - `interceptor.go`: Dedizierter UDP-RTP Socket auf Port `8554/udp` sowie TCP-Interleaved Listener (`interceptingConn`) mit vorallokiertem 4-KB Lesepuffer für Zero-Allocation Socket-Reads (**0 Allokationen/Read**).
  - `video_pipe.go`: Video-Pipeline zwischen Kamera-Ingest und RTSP-Clients (`videoPipe`). Schreibt SSRC, Sequenznummern und Zeitstempel so um, dass der ausgehende Stream über Kamera-Session-Wechsel hinweg durchgehend bleibt (Keyframe-Gate nach jedem Wechsel, 5 s Timeout), hält die laufende GOP für neue Clients vor (`INSTANT_START`, Standard aus; Auslieferung in `OnPlay` über `ServerSession.WritePacketRTP`) und wiederholt bei ausbleibendem Video das letzte Keyframe einmal pro Sekunde (`HOLD_LAST_FRAME_SECONDS`, nur L 625; die L 620 pausiert ihren Stream absichtlich). Übernimmt SPS/PPS aus dem Stream in die SDP. `audio_codec: none` erzeugt einen reinen Videostream ohne Audio- und Backchannel-Media.

- **`pkg/h264x/`**:
  - `h264x.go`: Untersucht H.264-RTP-Payloads nach RFC 6184 ohne Dekodierung (Single NAL, STAP-A, FU-A): erkennt Keyframe-Beginn, liefert SPS/PPS und die Bildgröße aus dem SPS (`ParseSize`, `ResolutionLabel`).
  - `guard.go`: `ResolutionGuard` vergleicht die tatsächlich gelieferte mit der angeforderten Auflösung und entscheidet, wann die Anforderung wiederholt wird (10 s, 30 s, 60 s, dann dreimal alle 5 min).

- **`pkg/h265x/`**:
  - `h265x.go`: Untersucht H.265/HEVC-RTP-Payloads nach RFC 7798 ohne Dekodierung (Single NAL, Aggregation Packet, Fragmentation Unit): erkennt IRAP-Keyframe-Beginn, extrahiert VPS/SPS/PPS und liest die Bildgröße aus dem SPS (`ParseSize`, `ResolutionLabel`), sodass `videoPipe` in `pkg/rtsp` auch für H.265-Kameras SSRC-/Sequenz-/Timestamp-Kontinuität und GOP-Caching (`INSTANT_START`) bereitstellt.

- **`pkg/onvif/`**:
  - `auth.go`: RFC 2617 HTTP Digest Authentifizierung (zustandsloses HMAC-SHA256 Nonce-Management, MD5 Digest Berechnung mit `qop="auth"` & Legacy-Unterstützung), WS-Security UsernameToken (`PasswordDigest` via SHA-1 Nonce/Timestamp Hash sowie `PasswordText`), HTTP Basic Auth und Timing-Attack-sichere Validierung via `subtle.ConstantTimeCompare`.
  - `discovery.go`: **WS-Discovery Server** auf UDP Multicast `239.255.255.250:3702`.
  - `device.go`: Device Service (`GetDeviceInformation`, `GetCapabilities`, `GetServices`, `GetSystemDateAndTime`, `GetUsers`, `GetScopes`, `GetNetworkInterfaces` mit konfigurierbarer MAC-Adresse zur Vermeidung von HA Unique-ID-Konflikten bei Multi-Cam/Multi-Container-Setups, `<tt:Security>` Capabilities mit `UsernameToken` und `HttpDigest`).
  - `media.go` & `media_configs.go`: Media Service mit dynamischer Multi-Channel-Unterstützung (`CameraChannel`). Erzeugt pro Kamera dedizierte Video- und Audio-Quellen (`VideoSource_1`, `VideoSource_2`, ...) sowie Profile (`Profile_<path>_Main`, `Profile_<path>_Sub`; bzw. `Profile_Main`/`Profile_Sub` im abwärtskompatiblen Ein-Kamera-Modus), routet `GetStreamUri` anhand des angeforderten `ProfileToken` auf den passenden RTSP-Pfad, spiegelt den aktiven Video-Codec (`H264` / `H265`) über `CameraChannel.VideoCodecFunc` (`Stream.ResolveVideoCodec`) dynamisch in `GetProfiles`, `GetProfile`, `GetVideoEncoderConfigurations` und `GetVideoEncoderConfigurationOptions` wider (unter dauerhafter Beibehaltung von `<tt:H264>` für NVR-/Scrypted-Kompatibilität) und stellt `GetServiceCapabilities`, Audio-Encoder-Konfigurationen sowie `GetOSDs` bereit.
  - `events.go`: Event Service (WS-BaseNotification PullPoint für Motion-Events mit kamera-spezifischem `VideoSourceConfigurationToken` Mapping, `SetSynchronizationPoint` & `Subscribe` für Scrypted / ONVIF NVRs).
  - `deviceio.go`: DeviceIO / Relay / Auxiliary Service für Licht- und Sirenensteuerung.
  - `recording.go`, `replay.go`, `search.go`: **ONVIF Profile G Services** zur standardisierten Suche und Wiedergabe von SD-Karten-Aufnahmen in NVRs.
  - `server.go`: HTTP Server auf Port `8000` (SOAP Dispatcher mit Triple-Auth via `authenticateSOAP`: HTTP Digest, HTTP Basic und WS-Security, Multi-Channel-Registrierung `SetChannels`/`AddChannel`).
  - `api.go`: HTTP REST-API Endpunkte (`/api/cameras`, `/api/cameras/<path>/{status,light,debug/command,sdcard/events,...}`, sowie abwärtskompatibel `/api/status`, `/api/light`, `/api/sdcard/*` mit optionalem `?camera=<path>` Filter) mit HTTP Basic/Digest Auth Schutz für Home Assistant; liefert gecachte Videos mit vollem HTTP 206 Range-Request-Support (`http.ServeFile`), extrahierte 5s-Thumbnails (`/thumbnail.jpg`) sowie Live-Keyframe-Snapshots (`LatestKeyframeAnnexB` + `FFmpegExtractor`) für ONVIF `SnapshotUri`. Optional (`DEBUG_API`, Standard aus): `POST /api/debug/command` (bzw. `/api/cameras/<path>/debug/command`) reicht einen einzelnen Kamera-Befehl durch; ohne `"write": true` nur `get_…`-Befehle, Antworten ohne Zugangsdaten.

- **`pkg/redact/`**:
  - `redact.go`: Entfernt Zugangsdaten aus JSON-Dokumenten, bevor sie angezeigt oder geloggt werden (Werte von Schlüsseln mit `pass`, `pwd`, `psk`, `token`, `secret`, `key`, `sct`, `auth`, `cert`, `credential`, `sign`). Nicht parsebare Eingaben werden vollständig ersetzt.

- **`pkg/mqtt/`**:
  - Modularisiert in vier fokussierte Komponenten:
    - `client.go`: Verbindungs-Lifecycle, Auto-Reconnect, Last-Will-and-Testament (LWT), Multi-Device-Verwaltung (`RegisterCamera`) für parallelen Betrieb mehrerer Kameras über eine gemeinsame MQTT-Verbindung.
    - `discovery.go`: Home Assistant Auto-Discovery für alle Entitäten pro Kamera unter Verwendung der technisch eindeutigen ID (`deviceID`) für Topics und konfigurierbaren Display-Namen (`name` -> `Steinel <Name>`).
    - `state.go`: Status- und Telemetrie-Publizierung pro Kamera (`steinel/<deviceID>/...`) sowie Aufnahme-Events (`PublishRecordingEvent` mit pfadbasierten URLs `/api/cameras/<path>/sdcard/events/...`).
    - `command.go`: Sicheres Parsen und Dispatching eingehender MQTT-Kommandos an die Callbacks der jeweils adressierten Kamera.
  - `camera_info.go`: Diagnose-Sensoren für Werte, die die Kamera selbst meldet (WLAN-Signal, SD-Karte frei / belegt / Größe und Status, Firmware). Sie werden nur angekündigt, wenn der Treiber `Callbacks.CameraInfo` setzt; höhere Schichten enthalten dafür keine Modellweichen.
  - `camera_settings.go` und `camera_controls.go`: Entitäten für kameraseitige Einstellungen der L 625 (Zeitstempel, Lautstärke, Erkennung, Erkennungsrahmen, SD-Aufnahme, Licht bei Bildänderung, Firmware-Update, Neustart). Jede Entität wird nur angekündigt, wenn der Treiber den passenden Setter liefert.
  - Vollständige Dependency Injection über den injizierten `events.Bus` (keine Singletons).

- **`pkg/events/`**:
  - `events.go`: Thread-sicherer modularer Publish/Subscribe-Event-Bus (`Bus`), instanziiert in `app.App` und per Dependency Injection an Driver, WebRTC, ONVIF und MQTT übergeben (mit Fallback auf `GlobalBus`).

- **`pkg/mcu/`**:
  - `mcu.go`: Parser für 18-Byte (36 Hex-Zeichen) MCU-UART-Frames (`5A0F0F...`) und Command-Builder für Dimmstufen, Nachlaufzeit, Grundlicht, PIR-Sensitivität, Lux-Schwelle und Sirene.
  - `lux.go`: Zentrale Steinel 26-Stufen Dämmerungstabelle (`LuxTable`: 2 lx bis 2000 lx, Stufen 0–25) und mathematische Konvertierungsfunktionen (`StepToLux`, `LuxToStep`) zur modellübergreifenden Vereinheitlichung von L 620 ASCII-Zeichen und L 625 Rohwert-Schwellen.

- **`ha-addon/` & `ha-addon-beta/` (Home Assistant Add-ons)**:
  - `config.yaml`: Manifest (Schema mit `cameras: list(schema)` und abwärtskompatiblen Einzelkamera-Optionen, `host_network: true`, `services: ["mqtt:want"]`, `reset_pairing: bool`).
  - `build.yaml`: Verknüpfung mit pre-built Multi-Arch Image `ghcr.io/afrouper/steinel-cam-bridge:{arch}`.
  - `DOCS.md` & `CHANGELOG.md`: In-App Dokumentation und Versionshistorie inkl. Multi-Kamera-Konfigurationsbeispielen.
  - `translations/`: Sprachdateien (`de.yaml`, `en.yaml`) für das Home Assistant Einstellungs-Formular.
  - *Regel*: `ha-addon` hält stets die aktuelle Stable-Version (konkreter Tag, kein `latest`). `ha-addon-beta` wird für Tests und Vorabveröffentlichungen genutzt.

- **`scripts/`**:
  - `setup-sdk.sh` / `setup-sdk.ps1`: Lädt Nabto SDK Header und Libraries für lokale Entwicklung herunter.
  - `run-dev.sh` / `run-dev.ps1`: Startskripte für den lokalen Entwicklungsbetrieb.

- **`examples/`**:
  - `docker-compose.yml`: Beispiel-Konfiguration für Standalone-Docker-Setups.

- **`extracts/`**:
  - Nur für Entwickler und Agenten zum Nachschlagen von Reverse-Engineering-Traces, App-Disassembly und Mitschnitten. Darf **nicht** ins Git eingecheckt werden.

- **`tools/`**:
  - `mock-camera`: Mock-Kamera zur Protokollanalyse des Xiongmai Sofia Protokolls (L 620).
  - `test-pure-nabto`: Standalone-Diagnosetool zur schnellen Direktprüfung der Pure-Go Nabto-Verbindung gegen Kameras im LAN.
  - `stream-sim`: Spielt eine Annex-B-H.264-Datei wie den Livestream der L 625 durch die RTSP-Schicht (feste Bildrate, kein Audio) und simuliert Kamera-Ausfälle mit neuer RTP-Nummerierung, um Instant Start, Stream-Kontinuität und Hold-Frame mit echten Playern (ffprobe, ffmpeg, VLC) ohne Leuchte zu prüfen.

---

## 3. Lead Developer Patterns & Architektur-Prinzipien

Dieses Repository folgt strengen Software-Engineering- und Clean-Code-Standards. Jeder Entwickler und jeder KI-Agent muss diese Prinzipien zwingend einhalten:

### 1. Lesbarkeit & Modularität VOR maximalem Performancegewinn ("Clarity over Cleverness")
- **Grundsatz:** Lesbarer, sauber strukturierter, verständlicher und wartbarer Code hat **ausnahmslos Vorrang** vor esoterischen Micro-Optimierungen, vorzeitiger Optimierung (*Premature Optimization*), Assembler-Tricks oder unübersichtlichen Monster-Schleifen.
- **Tuning-Grenzen:** Performance- und Speicher-Optimierungen sind ausschließlich dann zulässig, wenn sie die architektonische Klarheit und Lesbarkeit nicht beeinträchtigen (z. B. Standard-Idiome wie `sync.Pool`, vorallokierte Socket-Puffer oder `Reader.Reset()`).
- **Verbot von monolithischen Verschmelzungen:** Logisch getrennte Verarbeitungsstufen (wie Audio-Dekodierung, Resampling und Encoding) dürfen **niemals** in eine einzige unlesbare Schleife gezwungen werden. Jeder Schritt muss modular, isoliert verständlich und separat testbar bleiben.

### 2. Strikte Abstraktion über Interfaces
- **Polymorphismus statt Sonderfall-Abfragen:** Subsysteme kommunizieren ausschließlich über klar definierte Interfaces (`driver.CameraDriver`, `storage.RecordingProvider`, `nabto.Driver`, `events.EventBus`), niemals über konkrete Implementierungstypen.
- **Keine Modellspezifika in höheren Schichten:** Modellspezifische Eigenheiten (z. B. Nabto vs. Sofia, L 625 vs. L 620) gehören strikt und ausschließlich in den jeweiligen Treiber (`pkg/driver/l625.go`, `pkg/driver/l620.go`). Der Supervisor, der RTSP-Server, ONVIF oder MQTT dürfen **niemals** modellspezifische Weichen wie `if isL620` oder `currentXMDriver` enthalten.
- **Compile-Time Interface Assertions:** Jede konkrete Implementierung muss ihre Interface-Konformität zwingend zur Compile-Zeit absichern:
  ```go
  var _ CameraDriver = (*L625Driver)(nil)
  var _ storage.RecordingProvider = (*L620Driver)(nil)
  ```

### 3. Saubere Modularisierung & Single Responsibility Principle (SRP)
- Jedes Paket und jede Quelldatei hat genau eine klar umrissene Verantwortung:
  - `signaling.go`: TURN, ICE & SDP-Aushandlung.
  - `media.go`: Medien-Ingest, Silence-Watchdog & PLI-Bursts.
  - `backchannel.go`: 2-Wege-Audio Chunking.
  - `mcu_dispatch.go`: Befehle & Sensortelemetrie.
- **Dateigrößen-Deckel:** Monolithische Quelldateien (> 400–500 Zeilen) sind zu vermeiden bzw. in fokussierte Module zu zerlegen.
- **Etablierte Go-Muster:**
  - **Factory-Pattern** (`driver.New(...)`, `events.NewBus()`) für saubere Instanziierung.
  - **Registry-Pattern** (`nabto.Register`, `nabto.New`) nach Vorbild der Go-Standardbibliothek (`database/sql`).

### 4. Vollständige Dependency Injection (DI) statt globaler Singletons
- **Verbot globaler Zustände:** Globale Singletons (`var GlobalBus`, globale Bridge-Instanzen) sind im Produktivcode verboten.
- **Explizite Übergabe:** Abhängigkeiten (wie der Event-Bus, Logger, Konfiguration) werden im Konstruktor (`New(...)`) explizit übergeben.
- **Isolierte Testbarkeit:** Jede Komponente muss in Unit-Tests isoliert, ohne globale Nebenwirkungen und ohne gegenseitige Beeinflussung instanziierbar und testbar sein.

### 5. Zukunftssicherheit & Leichte Erweiterbarkeit (Open-Closed-Prinzip)
- Die Architektur muss so aufgebaut sein, dass zukünftige Erweiterungen **ohne Refactoring bestehenden Kerncodes** möglich sind:
  - **Neue Kameramodelle** (z. B. Steinel L 605, Cam Light Solar) werden einfach als neuer `pkg/driver/l605.go` Treiber implementiert und registriert.
  - **Neue Audio-/Video-Codecs** (z. B. Opus, AAC-ELD, H.265) werden als modulare Filter/Transcoder in `pkg/audio` ergänzt, ohne die RTSP- oder WebRTC-Engine umzubauen.

---

## 4. Zentrale Sicherheits-, Concurrency- & Release-Regeln

1. **Aktualisierung von `AGENTS.md`**:
   - Sobald neue Go-Pakete, Dateien mit Kernverantwortlichkeiten, Konfigurationsoptionen (Flags/Env), Protokolle oder Architektur-Patterns hinzugefügt oder modifiziert werden, **muss diese `AGENTS.md` Datei zwingend aktualisiert und erweitert werden**.
   - Neue oder geänderte Schnittstellen müssen synchron in `README.md` und bei Bibliotheksänderungen in `THIRD_PARTY_LICENSES.md` dokumentiert werden.

2. **Hardware-Schonung der Kamera**:
   - Die Kameras besitzen schwache embedded CPUs. **Niemals mehrere parallele WebRTC-Sessions oder gleichzeitige SD-Downloads aufbauen** (Single-Flight Mutex beachten).
   - Nach Verbindungsabbrüchen immer den **30-Sekunden-Cooldown** einhalten.

3. **Zero Transcoding**:
   - Reiche H.264 NAL-Units und Audio-Pakete möglichst direkt weiter (< 0,3 % CPU-Last auf dem Host). Audio-Transcoding (G.711u zu AAC) erfolgt hocheffizient und ohne externe Tools (wie ffmpeg).

4. **Keine Secrets oder realen IPs im Git**:
   - `.key` Dateien, `.sdk/` Verzeichnisse, Traces und Binaries gehören in `.gitignore`.
   - Der QR-Code-String ist ein Secret (`did=...`, `pid=...`, `sct=...`, `pairPwd=...`). In Beispielen, Tests und Doku ausschließlich Platzhalter (`<IP_ADDRESS>`, `<DEVICE_ID>`, etc.) verwenden.
   - Secrets niemals im Klartext loggen oder in Code-Kommentaren hinterlegen.
   - In `go.mod` sind immer die höchsten stabilen Versionen der Dependencies zu verwenden.

5. **Urheberrecht & Keine proprietären Binaries im Container/Git**:
   - `libnabto_client.so` / `.dylib` ist proprietäres geistiges Eigentum der Nabto ApS und darf **nicht** im Git-Repository oder im Docker-Image auf `ghcr.io` bereitgestellt werden.
   - Der Distroless-Container nutzt `cmd/launcher` (`CGO_ENABLED=0`), um beim Erststart die in `$NABTO_SDK_VERSION` definierte Library im RAM-Stream direkt von Nabtos offiziellem GitHub-Repository zu laden und in `/data/lib/` zu cachen.

6. **Hierarchische Scopes**:
   - Alle MQTT-Topics müssen immer unter `<baseTopic>/<deviceID>/...` liegen, um Mehrkamera-Setups ohne Kollisionen zu unterstützen.

7. **Dokumentation**:
   - Code präzise und zielgerichtet kommentieren, besonders bei Protokoll-Decodierung, Bit-Operationen und Concurrency-Locks.
   - Dokumentationssprache ist Deutsch.

8. **Release & Versionierung**:
   - Releases erfolgen über Git-Tags nach Semantic Versioning: `v<MAJOR>.<MINOR>.<PATCH>` (z. B. `v1.0.0`) bzw. `v<MAJOR>.<MINOR>.<PATCH>-beta.<VERSION>` (z. B. `v1.0.0-beta.1`). Ein Push triggert den GitHub Actions Release-Workflow.
   - Ein Tag welches `beta` enthält führt zu einem PreRelease
   - Es ist erst der Build auf GitHub abzuwarten bevor die Metadaten in den HomeAssistant AddOns ergänzt werden
   - Es sind Releasenotes für die HomeAssistant AddOns zu erstellen

9. **Branching**:
  - Es sind Feature Branches nach dem GitHub Standard zu erstellen wenn größere Anpassungen gemacht werden
  - Jede Major oder Minor Version muss in einem Feature Branch erstellt werden
  - Im Zweifel Rückfrage ob es nicht nur ein Patch ist der in einer Patch Version resultiert
  - In den Branches können Tags nach genannten Vorgaben erstellt werden - diese Erzeugen auch ein Release Build und damit ein GitHub Release
    - Tags auf Basis von Branches **müssen** für `beta` Versionen erstellt sein. 

10. **Commit-Kennzeichnung (`Co-authored-by`)**:
    - Jeder KI-Agent, der einen Git-Commit erstellt, muss sich am Ende der Commit-Message nach einer Leerzeile selbst als Co-Autor per `Co-authored-by`-Trailer eintragen, damit auf GitHub nachvollziehbar ist, welcher Agent mitgewirkt hat:
      `Co-authored-by: <Agent-Name> <<noreply-Adresse>>`
    - Beispiele:
      - `Co-authored-by: OpenCode <noreply@opencode.ai>`
      - `Co-authored-by: Claude <noreply@anthropic.com>`
      - `Co-authored-by: Antigravity <noreply@antigravity.dev>`

---

## 5. Entwicklungs- & Build-Befehle

```bash
# 1. Lokale SDK-Artefakte herunterladen
# macOS / Linux:
./scripts/setup-sdk.sh
# Windows PowerShell:
.\scripts\setup-sdk.ps1

# 2. Lokalen Entwicklungs-Build starten
# macOS / Linux:
./scripts/run-dev.sh -key data/client.key -ip <IP_ADDRESS> -qr "did=de-xxxxxxx,pid=pr-xxxxx,sct=xxxx,pairPwd=xxxx"
# Windows PowerShell:
.\scripts\run-dev.ps1 -Key data/client.key -IP <IP_ADDRESS> -QR "did=de-xxxxxxx,pid=pr-xxxxx,sct=xxxx,pairPwd=xxxx"

# 3. Unit-Tests ausführen
# macOS:
DYLD_LIBRARY_PATH="$(pwd)/.sdk/lib" go test -v ./...
# Linux:
LD_LIBRARY_PATH="$(pwd)/.sdk/lib" go test -v ./...

# 4. Race-Condition-Detektor ausführen
DYLD_LIBRARY_PATH="$(pwd)/.sdk/lib" go test -race -v ./...

# 5. Native Binaries manuell kompilieren
# CGo-Daemon (steinel-bridge):
CGO_LDFLAGS="-L$(pwd)/.sdk/lib -lnabto_client" CGO_CFLAGS="-I$(pwd)/.sdk/include" go build -o steinel-bridge ./cmd/steinel-bridge
# CGo-freier Launcher (launcher):
CGO_ENABLED=0 go build -o launcher ./cmd/launcher

# 6. Multi-Arch Docker-Container lokal bauen
docker build -t steinel-cam-bridge .
```
