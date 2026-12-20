# Musictune Desktop

Port desktop dari [ArchiveTune](https://github.com/rukamori/ArchiveTune) (klien YouTube Music Android)
memakai [MyGo](https://mygo.run/) — native UI Go (`package ui`), tanpa webview.

## Fitur

- **Beranda**: shelf dari YouTube Music Home + Explore (playlist, album, lagu).
- **Cari**: lagu, album, playlist, artis, kategori.
- **Halaman browse**: album, playlist, artis, kategori (dengan "Putar semua").
- **Pemutar**: stream audio dari InnerTube (client `ANDROID_VR` / `VISIONOS`, itag 140 AAC),
  didekode `mygo/audio`, seek, volume, pause/next/prev, shuffle & repeat.
- **Antrean**: panel samping, lompat ke lagu, hapus, bersihkan.
- **Lirik**: LrcLib (synced) & YouTube Music (timed/plain), highlight baris + auto-scroll.
- **Disukai**: favorit lokal (tersimpan di `state.json`).
- **Akun**: satu tombol **Masuk dengan Google** ala BitChord desktop — Chrome/Edge/Brave dibuka dengan profil terpisah (passkey & 2FA jalan), login sampai halaman YouTube Music, tutup window browser, lalu app membaca cookie YouTube lewat mode headless + DevTools protocol (`Storage.getCookies`). Kalau tidak ada browser Chromium terpasang, otomatis jatuh ke window webview app (cookie via `mygo.Cookies`).

## Menjalankan

```sh
go tool mygo dev        # development + live reload
go test ./...           # test UI dengan tester tanpa window
go tool mygo vet .      # cek aturan UI MyGo
go tool mygo build      # package app
```

Test live ke YouTube Music asli:

```sh
ARCHIVETUNE_LIVE=1 go test -run TestLiveYouTubeMusic -v -timeout 180s
```

Drive app yang berjalan (build e2e + `mygo-automation`):

```sh
go build -tags e2e -o /tmp/archivetune-e2e . && MYGO_AUTOMATION=/tmp/archivetune.sock /tmp/archivetune-e2e &
go install github.com/egoist/mygo/plugins/automation/cmd/mygo-automation
mygo-automation open --socket /tmp/archivetune.sock
```

## Struktur

| File | Isi |
| --- | --- |
| `innertube.go` | Client InnerTube: home, search, browse, player/stream, lyrics, account; parsing JSON YouTube Music |
| `stream.go` | `rangeReader`: `io.ReadSeeker` di atas HTTP Range (chunk 1 MiB + prefetch) |
| `player.go` | Engine pemutaran: antrean, play/pause/seek, repeat/shuffle, ticker posisi |
| `app.go` | State (signal), navigasi, context daftar lagu, favorit, login/logout, fetch async |
| `ui.go` | View native UI: sidebar, halaman, player bar, panel antrean & lirik, cover art |
| `model.go` | Struct data & parser LRC/durasi |
| `browserlogin.go` | Login Google lewat Chrome/Edge/Brave profil terpisah: launch browser, headless + WebSocket CDP untuk `Storage.getCookies`, ekstrak cookie YouTube |
| `weblogin.go` | Login Google via window webview + `mygo.Cookies`, verifikasi akun otomatis |
| `store.go` | Persistensi `state.json` di `PathUserData` |
| `main.go` | Window MyGo & wiring |

## Batasan (MVP)

- Stream tanpa PO token: memakai client `VISIONOS` (URL-nya melayani seluruh file; `ANDROID_VR 1.65.10` hanya 1 MiB pertama → dipakai sebagai cadangan yang dicek range-nya). Bisa berubah bila YouTube mengubah kebijakan.
- Belum ada continuation (playlist > ~100 lagu / hasil beranda bertambah baru sebagian).
- Alur **Masuk dengan Google** (browser): mesinnya sudah diuji (Chrome terbuka dengan profil temp, headless + CDP membaca cookie, error bila belum login); login penuh dengan akun asli belum diuji otomatis karena butuh kredensial.
- OAuth device flow YouTube TV pernah dicoba tapi bearer token ditolak `WEB_REMIX` (HTTP 400) sehingga beranda tidak terpersonalisasi — jalur itu dihapus.
- Login lewat window webview (fallback otomatis saat tidak ada Chromium): Google meminta passkey yang tidak didukung WKWebView; pakai "Try another way" → password.
- Format WebM/Opus & HE-AAC tidak didekode (pilih AAC-LC MP4 itag 140).
- Belum ada equalizer, download, sponsorblock, sleep timer, Discord RPC, dsb.
